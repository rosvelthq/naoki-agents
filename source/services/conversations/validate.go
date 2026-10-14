package conversations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Every command and query validates itself. The service calls Validate first;
// conversations_test.go fails the build if a method's argument lacks it or
// accepts an empty OrganizationID.

func (c CreateThread) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if !c.Type.Valid() {
		return invalid("Type", fmt.Sprintf("%q is not a thread type", c.Type))
	}
	return nil
}

func (q GetThread) Validate() error        { return requireThread(q.OrganizationID, q.ThreadID) }
func (q ListVersionMarks) Validate() error { return requireThread(q.OrganizationID, q.ThreadID) }
func (q ListThreads) Validate() error      { return requireOrg(q.OrganizationID) }
func (q Queued) Validate() error           { return requireThread(q.OrganizationID, q.ThreadID) }

func (q LatestEvents) Validate() error {
	if err := requireOrg(q.OrganizationID); err != nil {
		return err
	}
	if len(q.ThreadIDs) == 0 {
		return invalid("ThreadIDs", "is empty")
	}
	if len(q.ThreadIDs) > MaxLatestEventsThreads {
		return invalid("ThreadIDs", fmt.Sprintf("has more than %d threads", MaxLatestEventsThreads))
	}
	for i, id := range q.ThreadIDs {
		if id == "" {
			return invalid(fmt.Sprintf("ThreadIDs[%d]", i), "is empty")
		}
	}
	return requireID("Kind", string(q.Kind))
}

func (c ForkThread) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	// 0 forks before the first row: none of the parent's history.
	if c.AtPosition < 0 {
		return invalid("AtPosition", "must be a published position or 0")
	}
	if c.TargetTicketID != nil && *c.TargetTicketID == "" {
		return invalid("TargetTicketID", "must not be empty when set")
	}
	return nil
}

func (c Append) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if len(c.Messages) == 0 {
		return invalid("Messages", "is empty")
	}
	for i, m := range c.Messages {
		if err := m.Validate(); err != nil {
			return fmt.Errorf("Messages[%d]: %w", i, err)
		}
	}
	return nil
}

func (c AppendSpawned) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if !uuidPattern.MatchString(c.TicketID) {
		return invalid("TicketID", "must be a UUID")
	}
	if c.TicketKind != "session" && c.TicketKind != "ticket" {
		return invalid("TicketKind", `must be "session" or "ticket"`)
	}
	if strings.TrimSpace(c.Name) == "" {
		return invalid("Name", "is required")
	}
	return nil
}

func (c Publish) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if len(c.MessageIDs) == 0 {
		return invalid("MessageIDs", "is empty")
	}
	return nil
}

func (q List) Validate() error {
	if err := requireThread(q.OrganizationID, q.ThreadID); err != nil {
		return err
	}
	if q.AfterPosition < 0 || q.Limit < 0 {
		return invalid("AfterPosition/Limit", "must not be negative")
	}
	return nil
}

func (q Tail) Validate() error {
	if err := requireThread(q.OrganizationID, q.ThreadID); err != nil {
		return err
	}
	if q.MaxRows <= 0 {
		return invalid("MaxRows", "must be positive")
	}
	if q.BeforePosition < 0 {
		return invalid("BeforePosition", "must not be negative")
	}
	return nil
}

func (c UpdateThread) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if c.Title == nil && c.Name == nil && c.Archived == nil {
		return invalid("UpdateThread", "changes nothing")
	}
	return nil
}

func (q GetMessage) Validate() error {
	if err := requireOrg(q.OrganizationID); err != nil {
		return err
	}
	return requireID("MessageID", q.MessageID)
}

func (c ReplacePayload) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if err := requireID("MessageID", c.MessageID); err != nil {
		return err
	}
	return c.Payload.validate()
}

func (c EditUserMessage) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if err := requireID("MessageID", c.MessageID); err != nil {
		return err
	}
	if err := requireID("AccountID", c.AccountID); err != nil {
		return err
	}
	if c.Text == "" {
		return invalid("Text", "is empty")
	}
	return nil
}

func (c DeleteUserMessage) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if err := requireID("MessageID", c.MessageID); err != nil {
		return err
	}
	return requireID("AccountID", c.AccountID)
}

func (c Redact) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if len(c.Types) == 0 {
		return invalid("Types", "is empty")
	}
	for _, t := range c.Types {
		// Redacting a type with no provider part would do nothing silently.
		if t != TypeAssistant && t != TypeToolResult {
			return invalid("Types", fmt.Sprintf("%q has no provider content to redact", t))
		}
	}
	if c.Before.IsZero() {
		return invalid("Before", "is required")
	}
	return nil
}

func (c AcquireLease) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if c.Kind != LeaseSend && c.Kind != LeaseAgentic {
		return invalid("Kind", fmt.Sprintf("%q is not a lease kind", c.Kind))
	}
	if err := requireID("AccountID", c.AccountID); err != nil {
		return err
	}
	if err := requireID("LeaseID", c.LeaseID); err != nil {
		return err
	}
	if c.Timeout <= 0 {
		return invalid("Timeout", "must be positive")
	}
	return nil
}

func (c TouchLease) Validate() error {
	return ReleaseLease(c).Validate()
}

func (c ReleaseLease) Validate() error {
	if err := requireThread(c.OrganizationID, c.ThreadID); err != nil {
		return err
	}
	if c.Kind != LeaseSend && c.Kind != LeaseAgentic {
		return invalid("Kind", fmt.Sprintf("%q is not a lease kind", c.Kind))
	}
	return requireID("LeaseID", c.LeaseID)
}

func (c SetVersionMark) Validate() error {
	if err := requireOrg(c.OrganizationID); err != nil {
		return err
	}
	if c.TurnID == "" {
		return invalid("TurnID", "is required")
	}
	if c.TicketID == "" {
		return invalid("TicketID", "is required")
	}
	if c.UpdatedBy == "" {
		return invalid("UpdatedBy", "is required")
	}
	return nil
}

// Validate checks that a new row is coherent: its author matches its type and
// its payload has the parts that type needs. These are the invariants that the
// old schema left to each writer, which is how one table ended up with eight
// shapes for four kinds of row.
func (m NewMessage) Validate() error {
	if !m.Type.Valid() {
		return invalid("Type", fmt.Sprintf("%q is not a row type", m.Type))
	}
	if err := m.Payload.validate(); err != nil {
		return err
	}
	has := func(p *string) bool { return p != nil && *p != "" }

	switch m.Type {
	case TypeUser:
		if !has(m.AccountID) {
			return invalid("AccountID", "is required on a user row")
		}
		if has(m.AgentID) {
			return invalid("AgentID", "must be empty on a user row")
		}
		var v UserView
		if err := strictView(m.Payload, &v); err != nil {
			return err
		}
		// Text may be empty: an image-only message has its attachments linked
		// in thr_message_attachments, outside the payload.

	case TypeAssistant:
		// AgentID is optional: the platform's own agent (sessions) is not a
		// catalog agent. TurnID is optional too: a response with no user row
		// before it (a job opening a SYSTEM thread) opens its own turn, and the
		// service stores the row's own id as its turn.
		if has(m.AccountID) {
			return invalid("AccountID", "must be empty on an assistant row")
		}
		if has(m.ToolCallID) {
			return invalid("ToolCallID", "belongs to tool results; calls live in the payload")
		}
		var v AssistantView
		if err := strictView(m.Payload, &v); err != nil {
			return err
		}
		if err := validateCalls(v, m.Payload); err != nil {
			return err
		}

	case TypeToolResult:
		if !has(m.ToolCallID) {
			return invalid("ToolCallID", "is required on a tool_result row")
		}
		var v ToolResultView
		if err := strictView(m.Payload, &v); err != nil {
			return err
		}
		// A human answering an interactive call is the author of the result;
		// a result without AccountID was produced by the tool itself.
		if (v.AnsweredBy != "") != has(m.AccountID) {
			return invalid("AccountID", "and Payload.View.answeredBy must be set together")
		}
		if has(m.AgentID) {
			return invalid("AgentID", "must be empty on a tool_result row")
		}
		var l ToolResultLLM
		if err := m.Payload.DecodeLLM(&l); err != nil {
			return invalid("Payload.LLM", "tool_result row needs its output")
		}

	case TypeEvent:
		var v EventView
		if err := strictView(m.Payload, &v); err != nil {
			return err
		}
		if err := v.validate(); err != nil {
			return err
		}
	}
	return nil
}

func (v EventView) validate() error {
	if v.Kind != EventTurnEnded && (v.HeadSHA != "" || v.Branch != "") {
		return invalid("Payload.View.headSha", fmt.Sprintf("headSha and branch belong to turn_ended, not %s", v.Kind))
	}
	if v.Kind != EventState && v.State != nil {
		return invalid("Payload.View.state", fmt.Sprintf("belongs to state, not %s", v.Kind))
	}
	if v.Kind != EventForked && (v.ToThreadID != "" || v.AtPosition != nil) {
		return invalid("Payload.View.toThreadId", fmt.Sprintf("toThreadId and atPosition belong to forked, not %s", v.Kind))
	}
	if v.Kind != EventSpawned && (v.TicketID != "" || v.TicketKind != "" || v.Name != "") {
		return invalid("Payload.View.ticketId", fmt.Sprintf("ticketId, ticketKind and name belong to spawned, not %s", v.Kind))
	}
	switch v.Kind {
	case EventTurnEnded:
		switch v.Status {
		case TurnCompleted, TurnInterrupted, TurnFailed:
		default:
			return invalid("Payload.View.status", fmt.Sprintf("%q is not a turn status", v.Status))
		}
		if err := validateTurnHead(v.HeadSHA, v.Branch); err != nil {
			return err
		}
	case EventNudge, EventNotice:
		if v.Text == "" {
			return invalid("Payload.View.text", fmt.Sprintf("is required on %s", v.Kind))
		}
	case EventAgentSwitched:
		if v.ToAgent == "" {
			return invalid("Payload.View.toAgent", "is required on agent_switched")
		}
	case EventModeChanged:
		if v.Mode == "" {
			return invalid("Payload.View.mode", "is required on mode_changed")
		}
	case EventState:
		if v.State == nil {
			return invalid("Payload.View.state", "is required on state")
		}
		if err := v.State.validate(); err != nil {
			return err
		}
	case EventForked:
		if v.ToThreadID == "" {
			return invalid("Payload.View.toThreadId", "is required on forked")
		}
		if v.AtPosition == nil || *v.AtPosition < 0 {
			return invalid("Payload.View.atPosition", "is required on forked and must not be negative")
		}
	case EventSpawned:
		if !uuidPattern.MatchString(v.TicketID) {
			return invalid("Payload.View.ticketId", "is required on spawned and must be a UUID")
		}
		if v.TicketKind != "session" && v.TicketKind != "ticket" {
			return invalid("Payload.View.ticketKind", `is required on spawned and must be "session" or "ticket"`)
		}
		if strings.TrimSpace(v.Name) == "" {
			return invalid("Payload.View.name", "is required on spawned")
		}
	case EventInterruptRequested, EventCompacted:
	default:
		return invalid("Payload.View.kind", fmt.Sprintf("%q is not an event kind", v.Kind))
	}
	return nil
}

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// validate enforces the limits of a state event: a summary is required,
// every text is bounded and no list carries an empty entry.
func (s StateView) validate() error {
	if strings.TrimSpace(s.Summary) == "" {
		return invalid("Payload.View.state.summary", "is required")
	}
	if utf8.RuneCountInString(s.Title) > MaxStateTitleRunes {
		return invalid("Payload.View.state.title", fmt.Sprintf("exceeds %d characters", MaxStateTitleRunes))
	}
	if utf8.RuneCountInString(s.Summary) > MaxStateSummaryRunes {
		return invalid("Payload.View.state.summary", fmt.Sprintf("exceeds %d characters", MaxStateSummaryRunes))
	}
	lists := []struct {
		field string
		items []string
	}{{"done", s.Done}, {"pending", s.Pending}, {"decisions", s.Decisions}, {"triedFailed", s.TriedFailed}}
	for _, list := range lists {
		field, items := list.field, list.items
		if len(items) > MaxStateItems {
			return invalid("Payload.View.state."+field, fmt.Sprintf("has more than %d items", MaxStateItems))
		}
		for i, item := range items {
			if strings.TrimSpace(item) == "" {
				return invalid(fmt.Sprintf("Payload.View.state.%s[%d]", field, i), "is empty")
			}
			if utf8.RuneCountInString(item) > MaxStateItemRunes {
				return invalid(fmt.Sprintf("Payload.View.state.%s[%d]", field, i), fmt.Sprintf("exceeds %d characters", MaxStateItemRunes))
			}
		}
	}
	return nil
}

// maxBranchLen bounds the branch name a turn_ended row carries; git refs
// have no hard limit, but a longer name is not one the platform creates.
const maxBranchLen = 255

// validateTurnHead checks the optional commit a turn ended on: absent is
// valid (older rows, sessions without a workspace), present must be a full
// lowercase SHA-1, and a branch only makes sense next to it.
func validateTurnHead(sha, branch string) error {
	if sha == "" {
		if branch != "" {
			return invalid("Payload.View.branch", "requires headSha")
		}
		return nil
	}
	if !isCommitSHA(sha) {
		return invalid("Payload.View.headSha", fmt.Sprintf("%q is not a 40-hex commit sha", sha))
	}
	if len(branch) > maxBranchLen || strings.ContainsAny(branch, " \t\r\n") {
		return invalid("Payload.View.branch", "is not a branch name")
	}
	return nil
}

func isCommitSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (p Payload) validate() error {
	if p.V != PayloadVersion {
		return invalid("Payload.V", fmt.Sprintf("must be %d", PayloadVersion))
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(p.View, &probe); err != nil {
		return invalid("Payload.View", "must be a JSON object")
	}
	return nil
}

// strictView decodes the view rejecting unknown fields, so a writer cannot
// smuggle provider content (raw arguments, full outputs) into the part that
// leaves the service.
func strictView(p Payload, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(p.View))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalid("Payload.View", err.Error())
	}
	return nil
}

func requireID(field, v string) error {
	if v == "" {
		return invalid(field, "is required")
	}
	return nil
}

// validateCalls checks that the human and provider sides of a response list
// the same calls, in the same order, with ids unique within the response.
// Ids may repeat across responses (providers reuse them); inside one they
// must not, or a result could not tell which call it answers.
func validateCalls(v AssistantView, p Payload) error {
	seen := make(map[string]bool, len(v.Calls))
	for i, c := range v.Calls {
		if c.ID == "" || c.Name == "" {
			return invalid(fmt.Sprintf("Payload.View.calls[%d]", i), "needs id and name")
		}
		if seen[c.ID] {
			return invalid(fmt.Sprintf("Payload.View.calls[%d].id", i), fmt.Sprintf("%q repeats within the response", c.ID))
		}
		seen[c.ID] = true
	}
	if len(p.LLM) == 0 {
		if len(v.Calls) > 0 {
			return invalid("Payload.LLM", "a response with calls needs their arguments")
		}
		return nil
	}
	var l AssistantLLM
	if err := json.Unmarshal(p.LLM, &l); err != nil {
		return invalid("Payload.LLM", err.Error())
	}
	if len(l.Calls) != len(v.Calls) {
		return invalid("Payload.LLM.calls", fmt.Sprintf("has %d calls, the view has %d", len(l.Calls), len(v.Calls)))
	}
	for i := range l.Calls {
		if l.Calls[i].ID != v.Calls[i].ID {
			return invalid(fmt.Sprintf("Payload.LLM.calls[%d].id", i), "does not match the view")
		}
	}
	return nil
}
