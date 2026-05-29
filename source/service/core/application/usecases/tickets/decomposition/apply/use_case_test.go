package apply

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketdecomposition"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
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

func (m fakeTicketMove) Move(_ context.Context, _, ticketID string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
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
func (*fakeTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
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
func (*fakeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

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

type fakeProjects struct {
	projects []project.Summary
}

func (f *fakeProjects) List(_ context.Context, _ string, _, _ int) ([]project.Summary, int, error) {
	return f.projects, len(f.projects), nil
}
func (*fakeProjects) Create(context.Context, project.Project) (string, error) { panic("unused") }
func (*fakeProjects) GetByID(context.Context, string, string) (*project.Project, error) {
	panic("unused")
}
func (*fakeProjects) Delete(context.Context, string, string) error { panic("unused") }
func (*fakeProjects) UpsertDirectives(context.Context, []project.Directive) error {
	panic("unused")
}
func (*fakeProjects) ListDirectives(context.Context, string, *project.DirectiveKind, int, int) ([]project.Directive, int, error) {
	panic("unused")
}
func (*fakeProjects) RemoveDirective(context.Context, string, string) error { panic("unused") }

type fakeLinks struct{}

func (*fakeLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { panic("unused") }
func (*fakeLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	panic("unused")
}
func (*fakeLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	panic("unused")
}
func (*fakeLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	return nil, nil
}
func (*fakeLinks) Remove(context.Context, string) error { panic("unused") }
func (*fakeLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	panic("unused")
}
func (*fakeLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	panic("unused")
}

// --- fake decompositions repo + queue ---

type fakeDecompositions struct {
	rows   []ticketdecomposition.Attempt
	events []ticketevent.Event
}

func (f *fakeDecompositions) Append(_ context.Context, e ticketevent.Event) (string, error) {
	e.ID = "dec-1"
	f.events = append(f.events, e)
	var a ticketdecomposition.Attempt
	_ = json.Unmarshal(e.Payload, &a)
	a.ID = e.ID
	f.rows = append(f.rows, a)
	return e.ID, nil
}

func (f *fakeDecompositions) GetByID(context.Context, string) (*ticketevent.Event, error) {
	return nil, nil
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
func (*fakeQueue) Complete(context.Context, string, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (*fakeQueue) Fail(context.Context, string, string, time.Time) error     { panic("unused") }
func (*fakeQueue) Cancel(context.Context, string) error                      { panic("unused") }
func (*fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (*fakeQueue) GetByID(context.Context, string) (*job.Job, error)         { panic("unused") }
func (*fakeQueue) Snooze(context.Context, string, string, time.Time) error   { panic("unused") }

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
	lk := &fakeLinks{}
	fd := &fakeDecompositions{}
	fq := &fakeQueue{}
	uc := NewUseCase(ft, tr, lk, fd, fq, broadcastutil.NoopBroadcast, fakeTicketMove{ft: ft}, Config{})
	return ft, fd, fq, uc
}

func threeChildResult() processdecomposition.Result {
	return processdecomposition.Result{
		JobID:     "job-X",
		ParentID:  "p-1",
		Summary:   "split into three",
		Reasoning: "three surfaces",
		Children: []processdecomposition.ChildTicket{
			{Title: "Refactor auth handlers", Body: "auth body", Labels: []string{"backend"}},
			{Title: "Extract session store", Body: "session body"},
			{Title: "Update login UI", Body: "ui body", Labels: []string{"frontend", "needs-design"}},
		},
	}
}

// --- tests ---

func TestExecute_HappyPath(t *testing.T) {
	ft, fd, fq, uc := newSeed()

	resp, err := uc.Execute(context.Background(), Command{
		JobID:  "job-X",
		Result: threeChildResult(),
	})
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
		want := "ticket:" + childID(i+1) + ":tickets_evaluation"
		if j.Idempotency != want {
			t.Errorf("enqueue[%d].Idempotency = %q, want %q", i, j.Idempotency, want)
		}
		if j.LockKey != "project:proj-1" {
			t.Errorf("enqueue[%d].LockKey = %q", i, j.LockKey)
		}
	}
}

func TestExecute_ZeroChildrenIsError(t *testing.T) {
	_, fd, fq, uc := newSeed()
	res := threeChildResult()
	res.Children = nil

	_, err := uc.Execute(context.Background(), Command{JobID: "job-X", Result: res})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(fd.rows) != 0 {
		t.Errorf("audit row written despite error: %v", fd.rows)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("jobs enqueued despite error")
	}
}

func TestExecute_DepthExceeded_SkipsCreatesButAuditsRefusal(t *testing.T) {
	ft, fd, fq, uc := newSeed()
	// Pretend the parent already has a chain of 2 ancestor decompositions:
	// the first ListRelations returns its parent, the next its
	// grandparent, and the third no parent. We seed only the immediate
	// CHILD_OF row; the depth walker will then ListRelations on the
	// new "current" id, which the fake doesn't recognise (returns nil) —
	// so we patch ListRelations to track depth via the cur id.
	ft.parentRels = []ticket.Relation{
		{Type: ticket.RelationChildOf, FromTicketID: "p-1", ToTicketID: "ancestor-1"},
	}
	// Override the fake to also return a parent edge for ancestor-1, no
	// edge for ancestor-2 (depth 2). That makes depthOf(p-1) == 2 ⇒
	// MaxDecompositionDepth, refuse.
	uc.tickets = &depthTickets{base: ft, chain: map[string]string{
		"p-1":        "ancestor-1",
		"ancestor-1": "ancestor-2",
	}}

	resp, err := uc.Execute(context.Background(), Command{
		JobID:  "job-X",
		Result: threeChildResult(),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.DepthExceeded {
		t.Errorf("DepthExceeded = false, want true")
	}
	if len(resp.ChildTicketIDs) != 0 {
		t.Errorf("created children despite depth gate: %v", resp.ChildTicketIDs)
	}
	if len(fq.enqueues) != 0 {
		t.Errorf("enqueued jobs despite depth gate")
	}

	// Audit row IS written (it records the refusal).
	if len(fd.rows) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(fd.rows))
	}
	if fd.rows[0].Reasoning != DepthExceededNote {
		t.Errorf("audit reasoning = %q, want %q", fd.rows[0].Reasoning, DepthExceededNote)
	}
	if len(fd.rows[0].ChildTicketIDs) != 0 {
		t.Errorf("audit child ids non-empty on refusal: %v", fd.rows[0].ChildTicketIDs)
	}

	// Parent NOT transitioned.
	if ft.updated != nil {
		t.Errorf("parent updated despite depth gate: %+v", ft.updated)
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
func (*depthTickets) RemoveRelation(context.Context, string) error { panic("unused") }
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
func (*depthTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

func TestExecute_RequiresJobIDAndParent(t *testing.T) {
	_, _, _, uc := newSeed()
	cases := []Command{
		{Result: threeChildResult()},                                    // no JobID
		{JobID: "j", Result: processdecomposition.Result{ParentID: ""}}, // no ParentID
	}
	for i, c := range cases {
		if _, err := uc.Execute(context.Background(), c); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}
