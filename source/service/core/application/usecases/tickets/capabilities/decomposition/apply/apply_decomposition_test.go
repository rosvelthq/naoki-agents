package apply

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	decomppayload "naokiagents/service/core/application/library/ticketeventappend/decomposed"
	"naokiagents/service/core/application/services/jobdispatch"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappend "naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/application/usecases/testutil"
	decomplib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketdecomposition"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
)

// --- fake tickets ---

type fakeTickets struct {
	parent       *ticket.Ticket
	parentRels   []ticket.Relation
	updated      *ticket.Ticket
	created      []ticket.Ticket
	addedLabels  []labeled
	linkedParent string
	linkedKids   []string
	mu           sync.Mutex
	createSeq    int
}

type labeled struct {
	TicketID string
	Label    string
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.parent != nil && f.parent.ID == id {
		cp := *f.parent
		return &cp, nil
	}
	for _, c := range f.created {
		if c.ID == id {
			cp := c
			return &cp, nil
		}
	}
	return nil, nil
}

type fakeTicketMove struct {
	ft *fakeTickets
}

func (m fakeTicketMove) Move(_ context.Context, ticketID string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	t, err := m.ft.GetByID(context.Background(), ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errors.New("ticket not found")
	}
	if _, err := t.ApplyMove(move); err != nil {
		return nil, err
	}
	if err := m.ft.Update(context.Background(), *t); err != nil {
		return nil, err
	}
	return &ticketmove.MoveResult{ID: t.ID, Status: string(t.Status), Substatus: t.Substatus}, nil
}

var _ ticketmove.TicketMoveService = fakeTicketMove{}

type fakeTicketAgents struct{}

func (*fakeTicketAgents) GetByTicketID(context.Context, string) (*ticket.TicketAgent, error) {
	return nil, nil
}
func (*fakeTicketAgents) SetAssignment(context.Context, string, *string) error { return nil }
func (*fakeTicketAgents) HasActiveAssignment(context.Context, string) (bool, error) {
	return false, nil
}

func (f *fakeTickets) Update(_ context.Context, t ticket.Ticket) error {
	cp := t
	f.updated = &cp
	return nil
}

func (f *fakeTickets) Create(_ context.Context, t ticket.Ticket) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createSeq++
	t.ID = childID(f.createSeq)
	f.created = append(f.created, t)
	return t.ID, nil
}

func (f *fakeTickets) AddLabel(_ context.Context, ticketID, label string) error {
	f.addedLabels = append(f.addedLabels, labeled{TicketID: ticketID, Label: label})
	return nil
}

func (f *fakeTickets) LinkChildren(_ context.Context, parentID string, ids []string) error {
	f.linkedParent = parentID
	f.linkedKids = append([]string(nil), ids...)
	return nil
}

func (f *fakeTickets) ListRelations(_ context.Context, ticketID string, _, _ int) ([]ticket.Relation, int, error) {
	if f.parent != nil && ticketID == f.parent.ID {
		return f.parentRels, len(f.parentRels), nil
	}
	return nil, 0, nil
}

// Unused.
func (*fakeTickets) Delete(context.Context, string) error { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error                    { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error)   { panic("unused") }
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*fakeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*fakeTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

// --- fake trackers / projects / links ---

type fakeTrackers struct {
	tracker *tickettracker.TicketTracker
}

func (f *fakeTrackers) GetByID(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
	return f.tracker, nil
}
func (*fakeTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (*fakeTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}
func (*fakeTrackers) Delete(context.Context, string) error { panic("unused") }

// --- fake decompositions repo + queue ---

type fakeDecompositions struct {
	testutil.TicketEventGetByIDNoop
	rows   []ticketdecomposition.Attempt
	events []ticketevent.Event
}

func (f *fakeDecompositions) Append(_ context.Context, e ticketevent.Event) (string, error) {
	e.ID = "dec-1"
	f.events = append(f.events, e)
	p, _ := decomppayload.DecodePayload(e.Payload)
	a := ticketdecomposition.Attempt{
		ParentTicketID: p.ParentTicketID,
		JobID:          e.JobID,
		Summary:        p.Summary,
		Reasoning:      p.Reasoning,
		ChildTicketIDs: p.ChildTicketIDs,
		Source:         ticketdecomposition.Source(p.Source),
	}
	a.ID = e.ID
	f.rows = append(f.rows, a)
	return e.ID, nil
}

func (f *fakeDecompositions) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	return nil, nil
}
func (f *fakeDecompositions) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

type fakeQueue struct {
	enqueues []job.Job
}

func (q *fakeQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	j.ID = "queued-" + itoa(len(q.enqueues)+1)
	q.enqueues = append(q.enqueues, j)
	return j, nil
}
func (*fakeQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (*fakeQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (*fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (*fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (*fakeQueue) Snooze(context.Context, job.Lease, string, time.Time) error { panic("unused") }
func (*fakeQueue) TouchActivityBatch(context.Context, []string) error         { return nil }

// --- helpers ---

func childID(n int) string { return "child-" + itoa(n) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

func newSeed() (*fakeTickets, *fakeDecompositions, *fakeQueue, *UseCase) {
	agentID := "agent-naoki"
	parent := &ticket.Ticket{
		ID:              "p-1",
		TicketTrackerID: "tt-1",
		Status:          ticket.StatusToDo,
		Name:            "parent",
		Description:     "parent body",
		Priority:        7,
		AssignedAgentID: &agentID,
	}
	ft := &fakeTickets{parent: parent}
	tr := &fakeTrackers{tracker: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "proj-1", OrganizationID: "org-1"}}
	fd := &fakeDecompositions{}
	fq := &fakeQueue{}
	uc := NewUseCase(ft, tr, &fakeTicketAgents{}, ticketeventappend.NewService(fd, broadcastutil.NoopBroadcast), jobdispatch.New(fq, nil), broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft}, Config{})
	return ft, fd, fq, uc
}

func threeChildCommand() Command {
	return Command{
		JobID:         "job-X",
		ParentID:      "p-1",
		EvaluationRef: "eval-1",
		Summary:       "split into three",
		Reasoning:     "three surfaces",
		Children: []decomplib.ChildTicket{
			{Title: "Refactor auth handlers", Body: "auth body", Labels: []string{"backend"}},
			{Title: "Extract session store", Body: "session body"},
			{Title: "Update login UI", Body: "ui body", Labels: []string{"frontend", "needs-design"}},
		},
	}
}

// --- tests ---

func TestExecute_HappyPath(t *testing.T) {
	ft, fd, fq, uc := newSeed()

	resp, err := uc.Execute(context.Background(), threeChildCommand())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.DepthExceeded {
		t.Errorf("DepthExceeded = true, want false")
	}
	if len(resp.ChildTicketIDs) != 3 {
		t.Errorf("ChildTicketIDs = %d, want 3", len(resp.ChildTicketIDs))
	}
	if len(resp.EnqueuedJobIDs) != 3 {
		t.Errorf("EnqueuedJobIDs = %d, want 3", len(resp.EnqueuedJobIDs))
	}
	if resp.DecompositionID != "dec-1" {
		t.Errorf("DecompositionID = %q", resp.DecompositionID)
	}

	// Children inherited tracker, agent, priority; status forced to TODO.
	if len(ft.created) != 3 {
		t.Fatalf("created = %d, want 3", len(ft.created))
	}
	for i, c := range ft.created {
		if c.TicketTrackerID != "tt-1" {
			t.Errorf("child %d: tracker = %q", i, c.TicketTrackerID)
		}
		if c.Priority != 7 {
			t.Errorf("child %d: priority = %d", i, c.Priority)
		}
		if c.AssignedAgentID == nil || *c.AssignedAgentID != "agent-naoki" {
			t.Errorf("child %d: agent = %v", i, c.AssignedAgentID)
		}
		if c.Status != ticket.StatusToDo {
			t.Errorf("child %d: status = %q, want TODO", i, c.Status)
		}
	}

	// Labels propagated.
	if len(ft.addedLabels) != 3 {
		t.Errorf("addedLabels = %v", ft.addedLabels)
	}

	// LinkChildren called with parent + all 3 ids.
	if ft.linkedParent != "p-1" || len(ft.linkedKids) != 3 {
		t.Errorf("linkedParent=%q kids=%v", ft.linkedParent, ft.linkedKids)
	}

	// Audit row written.
	if len(fd.rows) != 1 {
		t.Fatalf("decomposition rows = %d", len(fd.rows))
	}
	row := fd.rows[0]
	if row.ParentTicketID != "p-1" || row.JobID != "job-X" {
		t.Errorf("audit row mismatch: %+v", row)
	}
	if len(row.ChildTicketIDs) != 3 {
		t.Errorf("audit child count = %d", len(row.ChildTicketIDs))
	}
	if row.Source != ticketdecomposition.SourceAutomated {
		t.Errorf("audit source = %q", row.Source)
	}

	// Parent transitioned to BLOCKED.
	if ft.updated == nil || ft.updated.Status != ticket.StatusBlocked {
		t.Errorf("parent updated = %+v", ft.updated)
	}

	// One EVALUATION job per child, idempotency keys + lock keys correct.
	if len(fq.enqueues) != 3 {
		t.Fatalf("enqueues = %d", len(fq.enqueues))
	}
	for i, j := range fq.enqueues {
		if j.Kind != job.KindEvaluation {
			t.Errorf("enqueue[%d].Kind = %q", i, j.Kind)
		}
		want := "org:org-1:ticket:" + childID(i+1) + ":tickets_evaluation"
		if j.Idempotency != want {
			t.Errorf("enqueue[%d].Idempotency = %q, want %q", i, j.Idempotency, want)
		}
		if j.LockKey != "org:org-1:project:proj-1" {
			t.Errorf("enqueue[%d].LockKey = %q", i, j.LockKey)
		}
	}
}

func TestExecute_ZeroChildren_FallbackExecution(t *testing.T) {
	ft, fd, fq, uc := newSeed()
	cmd := threeChildCommand()
	cmd.Children = nil

	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.FallbackExecution {
		t.Errorf("FallbackExecution = false, want true")
	}
	if len(resp.ChildTicketIDs) != 0 {
		t.Errorf("created children: %v", resp.ChildTicketIDs)
	}
	if len(fd.rows) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(fd.rows))
	}
	if fd.rows[0].Reasoning != ExecuteAsUnitNote {
		t.Errorf("audit reasoning = %q, want %q", fd.rows[0].Reasoning, ExecuteAsUnitNote)
	}
	if len(fq.enqueues) != 1 {
		t.Fatalf("enqueues = %d, want 1 execution", len(fq.enqueues))
	}
	if fq.enqueues[0].Kind != job.KindExecution {
		t.Errorf("enqueue kind = %q, want EXECUTION", fq.enqueues[0].Kind)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusToDo {
		t.Errorf("parent should be TODO for execution, got %+v", ft.updated)
	}
}

func TestExecute_ZeroChildren_RequiresEvaluationRef(t *testing.T) {
	_, _, _, uc := newSeed()
	cmd := threeChildCommand()
	cmd.Children = nil
	cmd.EvaluationRef = ""

	if _, err := uc.Execute(context.Background(), cmd); err == nil {
		t.Fatal("expected error without EvaluationRef")
	}
}

func TestExecute_DepthExceeded_FallbackExecution(t *testing.T) {
	ft, fd, fq, uc := newSeed()
	ft.parentRels = []ticket.Relation{
		{Type: ticket.RelationChildOf, FromTicketID: "p-1", ToTicketID: "ancestor-1"},
	}
	uc.tickets = &depthTickets{base: ft, chain: map[string]string{
		"p-1": "ancestor-1",
	}}
	cmd := threeChildCommand()

	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.DepthExceeded || !resp.FallbackExecution {
		t.Errorf("DepthExceeded=%v FallbackExecution=%v", resp.DepthExceeded, resp.FallbackExecution)
	}
	if len(resp.ChildTicketIDs) != 0 {
		t.Errorf("created children despite depth gate: %v", resp.ChildTicketIDs)
	}
	if len(fq.enqueues) != 1 || fq.enqueues[0].Kind != job.KindExecution {
		t.Errorf("expected one EXECUTION enqueue, got %+v", fq.enqueues)
	}
	if len(fd.rows) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(fd.rows))
	}
	if fd.rows[0].Reasoning != DepthExceededNote {
		t.Errorf("audit reasoning = %q, want %q", fd.rows[0].Reasoning, DepthExceededNote)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusToDo {
		t.Errorf("parent should be TODO for execution fallback, got %+v", ft.updated)
	}
}

// depthTickets wraps fakeTickets to synthesize a multi-hop CHILD_OF
// chain for the depth gate test. Only ListRelations needs the override —
// every other method delegates.
type depthTickets struct {
	base  *fakeTickets
	chain map[string]string
}

func (d *depthTickets) ListRelations(_ context.Context, ticketID string, _, _ int) ([]ticket.Relation, int, error) {
	if parent, ok := d.chain[ticketID]; ok {
		rels := []ticket.Relation{{Type: ticket.RelationChildOf, FromTicketID: ticketID, ToTicketID: parent}}
		return rels, 1, nil
	}
	return nil, 0, nil
}

// Delegate every other method to base.
func (d *depthTickets) GetByID(ctx context.Context, id string) (*ticket.Ticket, error) {
	return d.base.GetByID(ctx, id)
}
func (d *depthTickets) Update(ctx context.Context, t ticket.Ticket) error {
	return d.base.Update(ctx, t)
}
func (d *depthTickets) Create(ctx context.Context, t ticket.Ticket) (string, error) {
	return d.base.Create(ctx, t)
}
func (d *depthTickets) AddLabel(ctx context.Context, id, l string) error {
	return d.base.AddLabel(ctx, id, l)
}
func (d *depthTickets) LinkChildren(ctx context.Context, parent string, ids []string) error {
	return d.base.LinkChildren(ctx, parent, ids)
}
func (*depthTickets) Delete(context.Context, string) error { panic("unused") }
func (*depthTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*depthTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*depthTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*depthTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*depthTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*depthTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*depthTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*depthTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (*depthTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (*depthTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*depthTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*depthTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*depthTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*depthTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*depthTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*depthTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*depthTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*depthTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func TestExecute_RequiresJobIDAndParent(t *testing.T) {
	_, _, _, uc := newSeed()
	cases := []Command{
		func() Command { c := threeChildCommand(); c.JobID = ""; return c }(), // no JobID
		{JobID: "j"}, // no ParentID
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}

func (*depthTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*depthTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*depthTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*depthTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*depthTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
func (*depthTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*depthTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*depthTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*depthTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }
