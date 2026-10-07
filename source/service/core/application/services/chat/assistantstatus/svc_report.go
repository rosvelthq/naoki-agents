package assistantstatus

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const (
	maxItems        = 30
	maxSummaryRunes = 280
	maxPending      = 3
)

type request struct {
	accountID string
	orgID     string
	scope     string
	since     time.Time
	projectID string
	now       time.Time
	note      string
}

// item is one ticket of the report with its session state, if any.
type item struct {
	output.WorkStatusItem
	state *conversations.StateView
}

func (s *service) report(ctx context.Context, req request) (string, error) {
	q := output.WorkStatusQuery{Since: req.since, ProjectID: req.projectID, Limit: maxItems}
	if req.scope == scopeMe {
		q.AccountID = req.accountID
	}
	rows, err := s.work.RecentWork(ctx, q)
	if err != nil {
		return "", fmt.Errorf("naoki_status: %w", err)
	}
	items := s.withStates(ctx, req.orgID, rows)

	var b strings.Builder
	fmt.Fprintf(&b, "%s · scope=%s · since %s (%s)", statusName, req.scope, req.since.Format("2006-01-02 15:04 UTC"), ago(req.since, req.now))
	if req.projectID != "" {
		fmt.Fprintf(&b, " · project %s", req.projectID)
	}
	if req.note != "" {
		fmt.Fprintf(&b, " · %s", req.note)
	}
	if len(items) == 0 {
		b.WriteString("\nNothing moved in this period.")
		return b.String(), nil
	}
	fmt.Fprintf(&b, " · %d item(s), newest first", len(items))
	if len(items) == maxItems {
		b.WriteString(" (cut at the newest 30)")
	}
	b.WriteByte('\n')

	if req.scope == scopeMe {
		for i, it := range items {
			writeItem(&b, i+1, it, req, nil)
		}
		return b.String(), nil
	}
	named := s.names(ctx, items)
	names := func(id string) string {
		if id == req.accountID {
			return "you (" + named(id) + ")"
		}
		return named(id)
	}
	for _, group := range groupByPerson(items) {
		label := names(group.person)
		if group.person == "" {
			label = "No one on it"
		}
		fmt.Fprintf(&b, "## %s (%d)\n", label, len(group.items))
		for i, it := range group.items {
			writeItem(&b, i+1, it, req, names)
		}
	}
	return b.String(), nil
}

// withStates attaches each session's latest state. A failed read is logged
// and the report goes on without states: status without summaries still
// answers the question.
func (s *service) withStates(ctx context.Context, orgID string, rows []output.WorkStatusItem) []item {
	out := make([]item, len(rows))
	var threads []string
	for i, r := range rows {
		out[i] = item{WorkStatusItem: r}
		if r.ChatThreadID != "" {
			threads = append(threads, r.ChatThreadID)
		}
	}
	if len(threads) == 0 {
		return out
	}
	if len(threads) > conversations.MaxLatestEventsThreads {
		threads = threads[:conversations.MaxLatestEventsThreads]
	}
	states, err := s.states.LatestEvents(ctx, conversations.LatestEvents{
		OrganizationID: orgID, ThreadIDs: threads, Kind: conversations.EventState,
	})
	if err != nil {
		s.log.Log(domainlog.NewWarn("naoki_status: session states unavailable", domainlog.Field("error", err.Error())))
		return out
	}
	for i := range out {
		row, ok := states[out[i].ChatThreadID]
		if !ok || out[i].ChatThreadID == "" {
			continue
		}
		var view conversations.EventView
		if err := row.Payload.DecodeView(&view); err == nil && view.Kind == conversations.EventState {
			out[i].state = view.State
		}
	}
	return out
}

func writeItem(b *strings.Builder, n int, it item, req request, names func(string) string) {
	kind := "ticket"
	if it.Kind == string(ticket.KindInteractive) {
		kind = "session"
	}
	fmt.Fprintf(b, "%d. %q — %s, %s, project %s, active %s", n, it.Name, kind, statusLabel(it.WorkStatusItem), it.ProjectName, ago(it.LastActivityAt, req.now))
	if ready := readiness(it.WorkStatusItem); ready != "" {
		fmt.Fprintf(b, " · %s", ready)
	}
	if it.AwaitingUser {
		if involves(it.WorkStatusItem, req.accountID) {
			b.WriteString(" · WAITING FOR YOUR ANSWER")
		} else if names != nil && owner(it.WorkStatusItem) != "" {
			fmt.Fprintf(b, " · waiting for an answer from %s", names(owner(it.WorkStatusItem)))
		} else {
			b.WriteString(" · waiting for an answer")
		}
	}
	if names != nil {
		if others := coworkers(it.WorkStatusItem); len(others) > 0 {
			labels := make([]string, len(others))
			for i, o := range others {
				labels[i] = names(o)
			}
			fmt.Fprintf(b, " · with %s", strings.Join(labels, ", "))
		}
	}
	fmt.Fprintf(b, " · id %s\n", it.TicketID)
	if it.state == nil {
		return
	}
	if summary := strings.TrimSpace(it.state.Summary); summary != "" {
		fmt.Fprintf(b, "   Now: %s\n", clip(summary, maxSummaryRunes))
	}
	if pending := it.state.Pending; len(pending) > 0 {
		if len(pending) > maxPending {
			pending = pending[:maxPending]
		}
		fmt.Fprintf(b, "   Pending: %s\n", strings.Join(pending, "; "))
	}
}

func statusLabel(it output.WorkStatusItem) string {
	label := it.Status
	if it.Substatus != "" && it.Substatus != it.Status {
		label += " (" + it.Substatus + ")"
	}
	return label
}

// readiness is whether the work waits on a review or a publish.
func readiness(it output.WorkStatusItem) string {
	switch ticket.Status(it.Status) {
	case ticket.StatusInReview:
		if ticket.Agentic(it.Agentic) == ticket.AgenticApproved {
			return "approved, ready to publish"
		}
		return "ready for review"
	case ticket.StatusDone, ticket.StatusDelivered:
		return "done"
	}
	return ""
}

// owner is the person a ticket is filed under: its first member (assignee
// or the participant who opened the session), else its creator.
func owner(it output.WorkStatusItem) string {
	if len(it.MemberAccountIDs) > 0 {
		return it.MemberAccountIDs[0]
	}
	return it.CreatorAccountID
}

func coworkers(it output.WorkStatusItem) []string {
	if len(it.MemberAccountIDs) < 2 {
		return nil
	}
	return it.MemberAccountIDs[1:]
}

func involves(it output.WorkStatusItem, accountID string) bool {
	if accountID == "" {
		return false
	}
	if it.CreatorAccountID == accountID {
		return true
	}
	for _, m := range it.MemberAccountIDs {
		if m == accountID {
			return true
		}
	}
	return false
}

type personGroup struct {
	person string
	items  []item
}

// groupByPerson files each item once, under its owner, keeping the newest
// first inside a group and ordering groups by their newest item; the group of
// work with no one on it goes last.
func groupByPerson(items []item) []personGroup {
	index := map[string]int{}
	var groups []personGroup
	for _, it := range items {
		p := owner(it.WorkStatusItem)
		i, ok := index[p]
		if !ok {
			i = len(groups)
			index[p] = i
			groups = append(groups, personGroup{person: p})
		}
		groups[i].items = append(groups[i].items, it)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].person != "" && groups[j].person == ""
	})
	return groups
}

// names resolves people to their e-mail, falling back to the account id.
func (s *service) names(ctx context.Context, items []item) func(string) string {
	seen := map[string]bool{}
	var ids []string
	for _, it := range items {
		for _, id := range append([]string{it.CreatorAccountID}, it.MemberAccountIDs...) {
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	emails := map[string]string{}
	if s.accounts != nil && len(ids) > 0 {
		got, err := s.accounts.GetEmailsByAccountIDs(ctx, ids)
		if err != nil {
			s.log.Log(domainlog.NewWarn("naoki_status: account emails unavailable", domainlog.Field("error", err.Error())))
		} else {
			emails = got
		}
	}
	return func(id string) string {
		if e := strings.TrimSpace(emails[id]); e != "" {
			return e
		}
		return "account " + id
	}
}

// ago is a short relative time for the model to phrase naturally.
func ago(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
