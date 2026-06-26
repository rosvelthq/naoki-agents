package ticketcontext

import (
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/ticket"
)

// FormatForLLM renders a Snapshot for agent consumption.
func FormatForLLM(snap Snapshot, scope JobScope) string {
	var b strings.Builder
	tk := snap.Ticket
	fmt.Fprintf(&b, "Ticket ID: %s\n", tk.ID)
	fmt.Fprintf(&b, "Project ID: %s\n", snap.ProjectID)
	fmt.Fprintf(&b, "Status: %s\n", tk.Status)
	if tk.Substatus != "" && tk.Substatus != string(tk.Status) {
		fmt.Fprintf(&b, "Substatus: %s\n", tk.Substatus)
	}
	fmt.Fprintf(&b, "Name: %s\n", strings.TrimSpace(tk.Name))
	fmt.Fprintf(&b, "Description:\n%s\n", strings.TrimSpace(tk.Description))
	if len(snap.Labels) > 0 {
		fmt.Fprintf(&b, "Labels: %s\n", strings.Join(snap.Labels, ", "))
	}
	if tk.Confidence != nil {
		fmt.Fprintf(&b, "Confidence: %d\n", *tk.Confidence)
	}
	if tk.Effort != nil {
		fmt.Fprintf(&b, "Effort: %s\n", *tk.Effort)
	}
	b.WriteString("\n## Relations\n")
	b.WriteString(formatRelationsSummary(snap.Relations))
	b.WriteString("\n## Threads\n")
	if len(snap.ThreadTitles) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, th := range snap.ThreadTitles {
			fmt.Fprintf(&b, "- %s (%s)\n", th.ID, th.Type)
		}
	}
	b.WriteString("\n## Recent activity\n")
	if len(snap.Events) == 0 {
		b.WriteString("(none)\n")
	} else {
		for _, ev := range snap.Events {
			fmt.Fprintf(&b, "- [%s] %s %s\n", ev.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"), ev.Kind, ev.Status)
		}
	}
	if strings.TrimSpace(snap.EvalExcerpt) != "" {
		b.WriteString("\n## Latest evaluation\n")
		b.WriteString(strings.TrimSpace(snap.EvalExcerpt))
		b.WriteByte('\n')
	}
	if projectDefaultDiffers(snap.ProjectID, scope) {
		fmt.Fprintf(&b, "\nNote: ticket is in project %s (job default: %s).\n", snap.ProjectID, scope.ProjectID)
	}
	return b.String()
}

func formatRelationsSummary(rels ticket.Relations) string {
	var b strings.Builder
	if rels.Parent != nil {
		fmt.Fprintf(&b, "- CHILD_OF parent: %s\n", rels.Parent.ToTicketID)
	}
	for _, c := range rels.Children {
		fmt.Fprintf(&b, "- CHILD parent of: %s\n", c.FromTicketID)
	}
	for _, r := range rels.BlockedBy {
		fmt.Fprintf(&b, "- BLOCKED_BY: %s\n", r.ToTicketID)
	}
	for _, r := range rels.Blocks {
		fmt.Fprintf(&b, "- BLOCKS: %s\n", r.FromTicketID)
	}
	if b.Len() == 0 {
		return "(none)\n"
	}
	return b.String()
}

// FormatListTickets renders list rows.
func FormatListTickets(rows []ListTicketRow, scope JobScope) string {
	if len(rows) == 0 {
		return "(no tickets)\n"
	}
	var b strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&b, "- %s | %s | %s | project=%s\n", row.ID, row.Status, row.Name, row.ProjectID)
		if row.Description != "" {
			fmt.Fprintf(&b, "  %s\n", row.Description)
		}
		if projectDefaultDiffers(row.ProjectID, scope) {
			fmt.Fprintf(&b, "  Note: ticket is in project %s (job default: %s).\n", row.ProjectID, scope.ProjectID)
		}
	}
	return b.String()
}

// FormatThreads renders thread summaries.
func FormatThreads(threads []ThreadSummary) string {
	if len(threads) == 0 {
		return "(no threads)\n"
	}
	var b strings.Builder
	for _, th := range threads {
		fmt.Fprintf(&b, "- %s (%s)\n", th.ID, th.Type)
	}
	return b.String()
}

// FormatThreadDetail renders a thread with messages.
func FormatThreadDetail(d ThreadDetail, scope JobScope, ticketProjectID string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Thread ID: %s\nType: %s\nTicket ID: %s\n\n", d.Thread.ID, d.Thread.Type, d.Thread.TicketID)
	if len(d.Messages) == 0 {
		b.WriteString("(no messages)\n")
	} else {
		b.WriteString("## Messages\n")
		for _, m := range d.Messages {
			fmt.Fprintf(&b, "- [%s] %s: %s\n", m.CreatedAt.UTC().Format(time.RFC3339), m.Author, strings.TrimSpace(m.Message))
		}
	}
	if projectDefaultDiffers(ticketProjectID, scope) {
		fmt.Fprintf(&b, "\nNote: ticket is in project %s (job default: %s).\n", ticketProjectID, scope.ProjectID)
	}
	return b.String()
}

// FormatRelations renders relation rows.
func FormatRelations(rows []RelationRow, scope JobScope) string {
	if len(rows) == 0 {
		return "(no relations)\n"
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "- %s peer=%s name=%q status=%s project=%s\n",
			r.Role, r.PeerTicketID, r.PeerName, r.PeerStatus, r.PeerProjectID)
		if projectDefaultDiffers(r.PeerProjectID, scope) {
			fmt.Fprintf(&b, "  Note: peer is in project %s (job default: %s).\n", r.PeerProjectID, scope.ProjectID)
		}
	}
	return b.String()
}

// FormatActivity renders activity rows.
func FormatActivity(rows []ActivityRow, scope JobScope, ticketProjectID string) string {
	if len(rows) == 0 {
		return "(no activity)\n"
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "- [%s] %s %s — %s\n", r.CreatedAt, r.Kind, r.Status, r.Summary)
	}
	if projectDefaultDiffers(ticketProjectID, scope) {
		fmt.Fprintf(&b, "\nNote: ticket is in project %s (job default: %s).\n", ticketProjectID, scope.ProjectID)
	}
	return b.String()
}

func projectDefaultDiffers(projectID string, scope JobScope) bool {
	return projectID != "" && scope.ProjectID != "" && projectID != scope.ProjectID
}
