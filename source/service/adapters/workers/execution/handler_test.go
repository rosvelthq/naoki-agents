package execution

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	jobreadiness "naokiagents/service/core/application/services/jobreadiness"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// recordLogger captures every With modifier across the entire derived-logger tree.
// All instances share a single *[]func so With calls on any derived logger
// are visible from the root.
type recordLogger struct {
	shared *[]func(domainlog.Unknown) domainlog.Unknown
	local  []func(domainlog.Unknown) domainlog.Unknown
}

func newRecordLogger() *recordLogger {
	s := make([]func(domainlog.Unknown) domainlog.Unknown, 0)
	return &recordLogger{shared: &s}
}

func (r *recordLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	*r.shared = append(*r.shared, mod)
	next := append(append([]func(domainlog.Unknown) domainlog.Unknown{}, r.local...), mod)
	return &recordLogger{shared: r.shared, local: next}
}

func (r *recordLogger) Log(domainlog.Writable) {}

// hasKey checks whether any accumulated With modifier (across the whole tree)
// sets the given key in the "fields" or "labels" namespace.
func hasKey(shared *[]func(domainlog.Unknown) domainlog.Unknown, key string) bool {
	u := domainlog.Unknown{}
	for _, mod := range *shared {
		u = mod(u)
	}
	for _, ns := range u.Context {
		if _, ok := ns[key]; ok {
			return true
		}
	}
	return false
}

type stubTickets struct {
	t        *ticket.Ticket
	blockers []ticket.Relation
	byID     map[string]*ticket.Ticket
}

func (s stubTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if s.byID != nil {
		if t := s.byID[id]; t != nil {
			cp := *t
			return &cp, nil
		}
	}
	if s.t == nil || s.t.ID != id {
		return nil, nil
	}
	cp := *s.t
	return &cp, nil
}

func (stubTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (stubTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (stubTickets) Delete(context.Context, string) error                  { panic("unused") }
func (stubTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (stubTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (stubTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (stubTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (stubTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (stubTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (stubTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (stubTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (stubTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (stubTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (stubTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused")
}
func (stubTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (stubTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (s stubTickets) ListBlockers(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	if s.t != nil && s.t.ID == ticketID {
		return s.blockers, nil
	}
	return nil, nil
}
func (stubTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (stubTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (stubTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (stubTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (stubTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (stubTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (stubTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (stubTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (stubTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (stubTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (stubTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type stubTrackers struct {
	tr *tickettracker.TicketTracker
}

func (s stubTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	if s.tr == nil || s.tr.ID != id {
		return nil, nil
	}
	cp := *s.tr
	return &cp, nil
}

func (stubTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (stubTrackers) Update(context.Context, tickettracker.TicketTracker) error { panic("unused") }
func (stubTrackers) Delete(context.Context, string) error                      { panic("unused") }
func (stubTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}
func (stubTrackers) ListByOrganization(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}

type stubLinks struct {
	rows []vcs.RepositoryLinkWithRepo
}

func (s stubLinks) ListByProjectWithRepo(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
	return s.rows, nil
}

func (stubLinks) Create(context.Context, vcs.RepositoryLink) (string, error) { panic("unused") }
func (stubLinks) Delete(context.Context, string) error                       { panic("unused") }
func (stubLinks) GetByID(context.Context, string) (*vcs.RepositoryLink, error) {
	panic("unused")
}
func (stubLinks) ListByProject(context.Context, string) ([]vcs.RepositoryLink, error) {
	panic("unused")
}
func (stubLinks) Remove(context.Context, string) error { panic("unused") }
func (stubLinks) ExistsByProjectAndRepository(context.Context, string, string) (bool, error) {
	panic("unused")
}
func (stubLinks) GetProjectIDByRepositoryID(context.Context, string) (string, error) {
	panic("unused")
}
func (stubLinks) UpdateDefaultBranch(context.Context, string, string) error  { panic("unused") }
func (stubLinks) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
func (stubLinks) ListProjectIDsByRepositoryID(context.Context, string) ([]string, error) {
	return nil, nil
}

type stubImageBuilds struct {
	byRepo map[string]*repoimagebuild.Build
}

func (s stubImageBuilds) GetLatest(_ context.Context, repoID string) (*repoimagebuild.Build, error) {
	if s.byRepo == nil {
		return nil, nil
	}
	return s.byRepo[repoID], nil
}

func (stubImageBuilds) Upsert(context.Context, repoimagebuild.Build) (*repoimagebuild.Build, error) {
	panic("unused")
}
func (stubImageBuilds) MarkSucceeded(context.Context, string, string) error { panic("unused") }
func (stubImageBuilds) MarkFailed(context.Context, string, string) error    { panic("unused") }
func (stubImageBuilds) GetByFingerprint(context.Context, string, string) (*repoimagebuild.Build, error) {
	panic("unused")
}
func (stubImageBuilds) UpdateSmoke(context.Context, string, repoimagebuild.SmokeUpdate) error {
	panic("unused")
}

func readinessFrom(tickets stubTickets, trackers stubTrackers, links stubLinks, builds stubImageBuilds) interfaces.JobReadinessService {
	return jobreadiness.New(tickets, trackers, links, builds)
}

func handleableHarness(t *testing.T) *Handler {
	t.Helper()
	return New(nil, nil, nil, readinessFrom(
		stubTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1"}},
		stubTrackers{tr: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "prj-1"}},
		stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app"},
		}}},
		stubImageBuilds{byRepo: map[string]*repoimagebuild.Build{
			"repo-1": {Status: repoimagebuild.StatusSucceeded, Digest: "sha256:abc"},
		}},
	))
}

func TestHandle_Kind(t *testing.T) {
	h := New(nil, nil, nil, nil)
	if h.Kind() != job.KindExecution {
		t.Errorf("Kind() = %q, want %q", h.Kind(), job.KindExecution)
	}
}

func TestHandle_BadPayloadIsTerminalFailed(t *testing.T) {
	h := New(nil, nil, nil, nil)
	res, err := h.Handle(context.Background(), job.Job{
		ID: "j-1", Kind: job.KindExecution, Payload: []byte("not-json"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != job.LogStatusFailed {
		t.Errorf("status = %q, want Failed", res.Status)
	}
	if !strings.HasPrefix(res.Note, "payload:") {
		t.Errorf("note = %q, want payload: prefix", res.Note)
	}
}

func TestHandle_TracingFields(t *testing.T) {
	rl := newRecordLogger()
	h := New(nil, nil, nil, nil).WithLogger(rl)

	h.Handle(context.Background(), job.Job{ //nolint:errcheck
		ID: "j-exec-1", Kind: job.KindExecution, Payload: []byte("not-json"),
	})

	for _, key := range []string{"job_id", "kind"} {
		if !hasKey(rl.shared, key) {
			t.Errorf("logger never received key %q via With; mods count = %d", key, len(*rl.shared))
		}
	}
}

func TestHandle_RejectsEmptyTicket(t *testing.T) {
	h := New(nil, nil, nil, nil)
	res, err := h.Handle(context.Background(), job.Job{
		ID: "j", Kind: job.KindExecution,
		Payload: []byte(`{"tickets":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusFailed {
		t.Errorf("status = %q, want Failed", res.Status)
	}
	if !strings.Contains(res.Note, "ticket") {
		t.Errorf("note = %q", res.Note)
	}
}

func TestHandle_RejectsLegacyMultiTicketPayload(t *testing.T) {
	h := New(nil, nil, nil, nil)
	res, err := h.Handle(context.Background(), job.Job{
		ID: "j", Kind: job.KindExecution,
		Payload: []byte(`{"tickets":["a","b"]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusFailed {
		t.Fatalf("status = %q note = %q, want Failed", res.Status, res.Note)
	}
}

func TestIsHandleable_BadPayloadCritical(t *testing.T) {
	h := handleableHarness(t)
	rr, err := h.IsHandleable(context.Background(), job.Job{Payload: []byte("not-json")})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockCritical {
		t.Fatalf("got %+v", rr)
	}
}

func TestIsHandleable_MissingTicketCritical(t *testing.T) {
	h := New(nil, nil, nil, readinessFrom(
		stubTickets{t: nil},
		stubTrackers{tr: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "prj-1"}},
		stubLinks{}, stubImageBuilds{},
	))
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"ticket_id":"missing"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockCritical {
		t.Fatalf("got %+v", rr)
	}
}

func TestIsHandleable_NoRepoLinksCritical(t *testing.T) {
	h := New(nil, nil, nil, readinessFrom(
		stubTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1"}},
		stubTrackers{tr: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "prj-1"}},
		stubLinks{rows: nil},
		stubImageBuilds{},
	))
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"ticket_id":"t-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockCritical {
		t.Fatalf("got %+v", rr)
	}
	if !strings.Contains(rr.Reason, "no linked repositories") {
		t.Errorf("reason = %q", rr.Reason)
	}
}

func TestIsHandleable_PendingImageSnoozesFiveMinutes(t *testing.T) {
	h := New(nil, nil, nil, readinessFrom(
		stubTickets{t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1"}},
		stubTrackers{tr: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "prj-1"}},
		stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app"},
		}}},
		stubImageBuilds{byRepo: map[string]*repoimagebuild.Build{}},
	))
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"ticket_id":"t-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockMinor {
		t.Fatalf("got %+v", rr)
	}
	if rr.SnoozeDuration != readinessSnooze {
		t.Errorf("snooze = %v, want %v", rr.SnoozeDuration, readinessSnooze)
	}
}

func TestIsHandleable_OpenBlockerSnoozesFiveMinutes(t *testing.T) {
	h := New(nil, nil, nil, readinessFrom(
		stubTickets{
			t: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tt-1"},
			blockers: []ticket.Relation{
				{FromTicketID: "t-1", ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy},
			},
			byID: map[string]*ticket.Ticket{
				"blocker-1": {ID: "blocker-1", Status: ticket.StatusToDo},
			},
		},
		stubTrackers{tr: &tickettracker.TicketTracker{ID: "tt-1", ProjectID: "prj-1"}},
		stubLinks{rows: []vcs.RepositoryLinkWithRepo{{
			Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app"},
		}}},
		stubImageBuilds{byRepo: map[string]*repoimagebuild.Build{
			"repo-1": {Status: repoimagebuild.StatusSucceeded, Digest: "sha256:abc"},
		}},
	))
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"ticket_id":"t-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockMinor {
		t.Fatalf("got %+v", rr)
	}
	if rr.SnoozeDuration != readinessSnooze {
		t.Errorf("snooze = %v, want %v", rr.SnoozeDuration, readinessSnooze)
	}
	if !strings.Contains(rr.Reason, "BLOCKED_BY") {
		t.Errorf("reason = %q", rr.Reason)
	}
}

func TestIsHandleable_ReadyPasses(t *testing.T) {
	h := handleableHarness(t)
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"ticket_id":"t-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !rr.Pass {
		t.Fatalf("got %+v", rr)
	}
}

func TestIsHandleable_LegacySingleTicketPayload(t *testing.T) {
	h := handleableHarness(t)
	rr, err := h.IsHandleable(context.Background(), job.Job{
		Payload: []byte(`{"tickets":["t-1"],"summary_ref":"eval-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !rr.Pass {
		t.Fatalf("legacy shape should pass when deps ready: %+v", rr)
	}
}

func (stubTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (stubTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (stubTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (stubTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (stubTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
