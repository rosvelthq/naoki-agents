package dependencyanalyzer_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type recordingMove struct {
	moves []ticket.MoveCommand
}

func (m *recordingMove) Move(_ context.Context, _ string, _ string, cmd ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	m.moves = append(m.moves, cmd)
	return &ticketmove.MoveResult{Status: string(cmd.Status)}, nil
}

func openBlocker(id string) *ticket.Ticket {
	return &ticket.Ticket{ID: id, Status: ticket.StatusInProgress, TicketTrackerID: "trk"}
}

func TestApplyBlocker_NewBlockedWithDependency(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", Status: ticket.StatusToDo}
	var relations []ticket.Relation
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == dep.ID {
				cp := *dep
				return &cp, nil
			}
			if id == "blk" {
				return openBlocker(id), nil
			}
			return nil, nil
		},
		AddRelationFn: func(_ context.Context, r ticket.Relation) (string, error) {
			relations = append(relations, r)
			return "rel-1", nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return relations, len(relations), nil
		},
	}
	move := &recordingMove{}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: move})
	if err := svc.ApplyBlocker(context.Background(), "org", "dep", dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "blk", Reason: "overlap",
	}); err != nil {
		t.Fatal(err)
	}
	if len(relations) != 1 || relations[0].Type != ticket.RelationBlockedBy {
		t.Fatalf("relations = %+v", relations)
	}
	if len(move.moves) != 1 || move.moves[0].Status != ticket.StatusBlocked {
		t.Fatalf("moves = %+v", move.moves)
	}
	if move.moves[0].Agentic == nil || *move.moves[0].Agentic != ticket.AgenticDependency {
		t.Fatalf("agentic = %v", move.moves[0].Agentic)
	}
}

func TestApplyBlocker_InProgressMovesToBlocked(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", Status: ticket.StatusInProgress}
	var relations []ticket.Relation
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == dep.ID {
				cp := *dep
				return &cp, nil
			}
			if id == "blk" {
				return openBlocker(id), nil
			}
			return nil, nil
		},
		AddRelationFn: func(_ context.Context, r ticket.Relation) (string, error) {
			relations = append(relations, r)
			return "rel-1", nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return relations, len(relations), nil
		},
	}
	move := &recordingMove{}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: move})
	if err := svc.ApplyBlocker(context.Background(), "org", "dep", dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "blk", Reason: "overlap",
	}); err != nil {
		t.Fatal(err)
	}
	if len(move.moves) != 1 || move.moves[0].Status != ticket.StatusBlocked {
		t.Fatalf("moves = %+v", move.moves)
	}
}

func TestApplyBlocker_RejectsCycleAB(t *testing.T) {
	existing := []ticket.Relation{
		{ID: "r-1", FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy},
	}
	addCalled := false
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Status: ticket.StatusToDo}, nil
		},
		ListRelationsFn: func(_ context.Context, id string, _, _ int) ([]ticket.Relation, int, error) {
			var out []ticket.Relation
			for _, r := range existing {
				if r.FromTicketID == id || r.ToTicketID == id {
					out = append(out, r)
				}
			}
			return out, len(out), nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) {
			addCalled = true
			return "new-rel", nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: &recordingMove{}})
	err := svc.ApplyBlocker(context.Background(), "org", "A", dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "B", Reason: "would close cycle",
	})
	if !errors.Is(err, dependencyanalyzer.ErrCycleDetected) {
		t.Fatalf("err = %v, want ErrCycleDetected", err)
	}
	if addCalled {
		t.Fatal("AddRelation should not run when cycle detected")
	}
}

func TestApplyBlocker_AlreadyBlockedHuman_NoMove(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", Status: ticket.StatusBlocked}
	var relations []ticket.Relation
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == dep.ID {
				cp := *dep
				return &cp, nil
			}
			if id == "blk" {
				return openBlocker(id), nil
			}
			return nil, nil
		},
		AddRelationFn: func(_ context.Context, r ticket.Relation) (string, error) {
			relations = append(relations, r)
			return "rel-1", nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return relations, len(relations), nil
		},
	}
	move := &recordingMove{}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: move})
	if err := svc.ApplyBlocker(context.Background(), "org", "dep", dependencyanalyzer.DetectedBlocker{BlockerTicketID: "blk"}); err != nil {
		t.Fatal(err)
	}
	if len(relations) != 1 {
		t.Fatalf("relations = %+v", relations)
	}
	if len(move.moves) != 0 {
		t.Fatalf("expected no move, got %+v", move.moves)
	}
}

func TestAnalyzeDependencies_TextualPeer(t *testing.T) {
	self := &ticket.Ticket{ID: "self", TicketTrackerID: "trk", Description: "depends on NK-140"}
	peer := ticket.Ticket{ID: "peer-140", Name: "NK-140", Status: ticket.StatusInProgress}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == self.ID {
				cp := *self
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*self, peer}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			if id == "trk" {
				return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
			}
			return nil, nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, Trackers: trackers})
	res, err := svc.AnalyzeDependencies(context.Background(), "self")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blockers) == 0 || res.Blockers[0].BlockerTicketID != "peer-140" {
		t.Fatalf("blockers = %+v", res.Blockers)
	}
}

func TestAnalyzeDependencies_FileOverlapFromOpenPR(t *testing.T) {
	const peerID = "peer-id"
	self := &ticket.Ticket{
		ID:              "self",
		TicketTrackerID: "trk",
		Description:       "touch aa.go bb.go cc.go dd.go ee.go ff.go gg.go hh.go ii.go jj.go",
	}
	peer := ticket.Ticket{ID: peerID, Status: ticket.StatusInProgress}

	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == self.ID {
				cp := *self
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*self, peer}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{
				Link:       vcs.RepositoryLink{ID: "link-1", ProjectID: "proj", RepositoryID: "repo-1"},
				Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app", InstallationID: "inst-1"},
			}}, nil
		},
	}
	installations := &testutil.MockVCSInstallationRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.Installation, error) {
			return &vcs.Installation{ID: id, InstallationRID: "12345"}, nil
		},
	}
	provider := &testutil.MockVCSProvider{
		ListOpenPullRequestsFn: func(_ context.Context, _, _ string, _ output.ListOpenPROpts) ([]vcs.PullRequest, error) {
			return []vcs.PullRequest{{
				Number:     42,
				HeadBranch: "naoki/exec/" + peerID + "/1",
			}}, nil
		},
		ListPRFilesFn: func(_ context.Context, _, _ string, _ int) ([]vcs.PRFile, error) {
			return []vcs.PRFile{
				{Filename: "aa.go"}, {Filename: "bb.go"}, {Filename: "cc.go"}, {Filename: "dd.go"},
			}, nil
		},
	}
	vcsReg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(_ context.Context, _ string) (output.VCSProvider, error) {
			return provider, nil
		},
	}

	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{
		Tickets: tickets, Trackers: trackers, Links: links,
		Installations: installations, VCS: vcsReg,
	})
	res, err := svc.AnalyzeDependencies(context.Background(), self.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blockers) == 0 {
		t.Fatal("expected blockers")
	}
	top := res.Blockers[0]
	if top.BlockerTicketID != peerID {
		t.Fatalf("blocker = %q, want %q", top.BlockerTicketID, peerID)
	}
	if top.Confidence <= 0.7 {
		t.Fatalf("confidence = %v, want > 0.7", top.Confidence)
	}
	if top.Kind != dependencyanalyzer.BlockerKindFileOverlap {
		t.Fatalf("kind = %q", top.Kind)
	}
}

func TestAnalyzeDependencies_VCSErrorStillFindsTextualPeer(t *testing.T) {
	self := &ticket.Ticket{ID: "self", TicketTrackerID: "trk", Description: "depends on NK-55"}
	peer := ticket.Ticket{ID: "peer-55", Name: "NK-55", Status: ticket.StatusInProgress}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == self.ID {
				cp := *self
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*self, peer}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{
				Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app", InstallationID: "inst-1"},
			}}, nil
		},
	}
	installations := &testutil.MockVCSInstallationRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.Installation, error) {
			return &vcs.Installation{ID: id, InstallationRID: "12345"}, nil
		},
	}
	provider := &testutil.MockVCSProvider{
		ListOpenPullRequestsFn: func(_ context.Context, _, _ string, _ output.ListOpenPROpts) ([]vcs.PullRequest, error) {
			return nil, errors.New("github unavailable")
		},
	}
	vcsReg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(_ context.Context, _ string) (output.VCSProvider, error) { return provider, nil },
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{
		Tickets: tickets, Trackers: trackers, Links: links,
		Installations: installations, VCS: vcsReg,
	})
	res, err := svc.AnalyzeDependencies(context.Background(), self.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blockers) == 0 || res.Blockers[0].BlockerTicketID != "peer-55" {
		t.Fatalf("blockers = %+v", res.Blockers)
	}
}

type recordingEventAppend struct {
	reqs []interfaces.TicketEventAppendRequest
}

func (r *recordingEventAppend) Append(_ context.Context, reqs ...interfaces.TicketEventAppendRequest) ([]string, error) {
	r.reqs = append(r.reqs, reqs...)
	ids := make([]string, len(reqs))
	for i := range reqs {
		ids[i] = "evt-" + string(rune('a'+i))
	}
	return ids, nil
}

func TestApplySuggestions_AppendsDependencyHint(t *testing.T) {
	appendSvc := &recordingEventAppend{}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{EventAppend: appendSvc})
	blockers := []dependencyanalyzer.DetectedBlocker{{
		BlockerTicketID: "peer-1",
		Confidence:      0.5,
		Kind:            dependencyanalyzer.BlockerKindFileOverlap,
		Reason:          "file overlap 35%",
	}}
	if err := svc.ApplySuggestions(context.Background(), "org", "t-1", "job-1", blockers); err != nil {
		t.Fatal(err)
	}
	if len(appendSvc.reqs) != 1 {
		t.Fatalf("append calls = %d", len(appendSvc.reqs))
	}
	req := appendSvc.reqs[0]
	if req.Kind() != ticketevent.KindDependencyHint {
		t.Fatalf("kind = %q", req.Kind())
	}
	if req.RequestStatus() != ticketevent.StatusInfo {
		t.Fatalf("status = %q", req.RequestStatus())
	}
	raw, err := req.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		BlockerTicketID string  `json:"blocker_ticket_id"`
		Confidence      float64 `json:"confidence"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BlockerTicketID != "peer-1" || payload.Confidence != 0.5 {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestApplySuggestions_SkipsAutoBlockBand(t *testing.T) {
	appendSvc := &recordingEventAppend{}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{EventAppend: appendSvc})
	blockers := []dependencyanalyzer.DetectedBlocker{{
		BlockerTicketID: "peer-1",
		Confidence:      0.8,
	}}
	if err := svc.ApplySuggestions(context.Background(), "org", "t-1", "", blockers); err != nil {
		t.Fatal(err)
	}
	if len(appendSvc.reqs) != 0 {
		t.Fatalf("append calls = %d, want 0", len(appendSvc.reqs))
	}
}

func TestPreflightCheck_PassesJobIDToSuggestions(t *testing.T) {
	const peerID = "peer-id"
	appendSvc := &recordingEventAppend{}
	self := &ticket.Ticket{
		ID:              "self",
		TicketTrackerID: "trk",
		Description: "touch f01.go f02.go f03.go f04.go f05.go f06.go f07.go f08.go f09.go f10.go " +
			"f11.go f12.go f13.go f14.go f15.go f16.go f17.go f18.go f19.go f20.go",
	}
	peer := ticket.Ticket{ID: peerID, Status: ticket.StatusInProgress}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == self.ID {
				cp := *self
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*self, peer}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{
				Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app", InstallationID: "inst-1"},
			}}, nil
		},
	}
	installations := &testutil.MockVCSInstallationRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.Installation, error) {
			return &vcs.Installation{ID: id, InstallationRID: "12345"}, nil
		},
	}
	provider := &testutil.MockVCSProvider{
		ListOpenPullRequestsFn: func(_ context.Context, _, _ string, _ output.ListOpenPROpts) ([]vcs.PullRequest, error) {
			return []vcs.PullRequest{{Number: 1, HeadBranch: "naoki/exec/" + peerID + "/1"}}, nil
		},
		ListPRFilesFn: func(_ context.Context, _, _ string, _ int) ([]vcs.PRFile, error) {
			return []vcs.PRFile{
				{Filename: "f01.go"}, {Filename: "f02.go"}, {Filename: "f03.go"},
				{Filename: "f04.go"}, {Filename: "f05.go"}, {Filename: "f06.go"},
			}, nil
		},
	}
	vcsReg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(_ context.Context, _ string) (output.VCSProvider, error) { return provider, nil },
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{
		Tickets: tickets, Trackers: trackers, Links: links,
		Installations: installations, VCS: vcsReg, EventAppend: appendSvc,
	})
	if _, err := svc.PreflightCheck(context.Background(), "org", self.ID, "job-42"); err != nil {
		t.Fatal(err)
	}
	if len(appendSvc.reqs) == 0 {
		t.Fatal("expected dependency hint")
	}
	if appendSvc.reqs[0].RequestJobID() != "job-42" {
		t.Fatalf("job_id = %q", appendSvc.reqs[0].RequestJobID())
	}
}

func TestPreflightCheck_AutoBlocksAboveThreshold(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", TicketTrackerID: "trk", Description: "depends on NK-140", Status: ticket.StatusToDo}
	move := &recordingMove{}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == dep.ID {
				cp := *dep
				return &cp, nil
			}
			if id == "peer-140" {
				return openBlocker(id), nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{
				*dep,
				{ID: "peer-140", Name: "NK-140", Status: ticket.StatusInProgress, TicketTrackerID: "trk"},
			}, nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) { return "rel-1", nil },
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, Trackers: trackers, TicketMove: move})
	blocker, err := svc.PreflightCheck(context.Background(), "org", dep.ID, "job-1")
	if err != nil {
		t.Fatal(err)
	}
	if blocker == nil {
		t.Fatal("expected blocker")
	}
	if blocker.Confidence <= 0.7 {
		t.Fatalf("confidence = %v", blocker.Confidence)
	}
	if len(move.moves) != 1 || move.moves[0].Status != ticket.StatusBlocked {
		t.Fatalf("moves = %+v", move.moves)
	}
	if move.moves[0].Agentic == nil || *move.moves[0].Agentic != ticket.AgenticDependency {
		t.Fatalf("agentic = %v", move.moves[0].Agentic)
	}
}

func TestWireOnStart_BlocksTodoPeerWithDependency(t *testing.T) {
	dep := &ticket.Ticket{
		ID: "dep", TicketTrackerID: "trk",
		Description: "Must follow the design in: Design the auth module for nsb-kanban-backend (token issuance + middleware).",
		Status: ticket.StatusToDo,
	}
	peer := ticket.Ticket{
		ID: "peer-design", TicketTrackerID: "trk",
		Name: "Design the auth module for nsb-kanban-backend (token issuance + middleware)",
		Status: ticket.StatusToDo,
	}
	move := &recordingMove{}
	var relations []ticket.Relation
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == dep.ID {
				cp := *dep
				return &cp, nil
			}
			if id == peer.ID {
				cp := peer
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*dep, peer}, nil
		},
		AddRelationFn: func(_ context.Context, r ticket.Relation) (string, error) {
			relations = append(relations, r)
			return "rel-1", nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return relations, len(relations), nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, Trackers: trackers, TicketMove: move})
	if err := svc.WireOnStart(context.Background(), "org", dep.ID, "job-1"); err != nil {
		t.Fatal(err)
	}
	if len(relations) != 1 || relations[0].Type != ticket.RelationBlockedBy {
		t.Fatalf("relations = %+v", relations)
	}
	if len(move.moves) != 1 || move.moves[0].Status != ticket.StatusBlocked {
		t.Fatalf("moves = %+v", move.moves)
	}
	if move.moves[0].Agentic == nil || *move.moves[0].Agentic != ticket.AgenticDependency {
		t.Fatalf("agentic = %v", move.moves[0].Agentic)
	}
}

func TestApplyBlocker_IdempotentWhenEdgeExists(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", Status: ticket.StatusBlocked}
	ambig := ticket.AgenticAmbiguous
	dep.Agentic = &ambig
	existing := []ticket.Relation{
		{ID: "r-1", FromTicketID: "dep", ToTicketID: "blk", Type: ticket.RelationBlockedBy},
	}
	move := &recordingMove{}
	addCalled := false
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == "dep" {
				cp := *dep
				return &cp, nil
			}
			if id == "blk" {
				return &ticket.Ticket{ID: "blk", Status: ticket.StatusInProgress}, nil
			}
			return nil, nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) {
			addCalled = true
			return "rel-new", nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return existing, len(existing), nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: move})
	if err := svc.ApplyBlocker(context.Background(), "org", "dep", dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "blk", Reason: "name reference",
	}); err != nil {
		t.Fatal(err)
	}
	if addCalled {
		t.Fatal("AddRelation should be skipped when edge exists")
	}
	if len(move.moves) != 1 || move.moves[0].Agentic == nil || *move.moves[0].Agentic != ticket.AgenticDependency {
		t.Fatalf("should upgrade to DEPENDENCY, moves = %+v", move.moves)
	}
}

func TestApplyBlocker_SkipsWhenBlockerDone(t *testing.T) {
	dep := &ticket.Ticket{ID: "dep", Status: ticket.StatusToDo}
	move := &recordingMove{}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == "dep" {
				cp := *dep
				return &cp, nil
			}
			if id == "blk" {
				return &ticket.Ticket{ID: "blk", Status: ticket.StatusDone}, nil
			}
			return nil, nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, TicketMove: move})
	if err := svc.ApplyBlocker(context.Background(), "org", "dep", dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "blk", Reason: "name reference",
	}); err != nil {
		t.Fatal(err)
	}
	if len(move.moves) != 0 {
		t.Fatalf("expected no move when blocker done, moves = %+v", move.moves)
	}
}

func TestPostPublishCheck_BlocksOnHighOverlap(t *testing.T) {
	const peerID = "peer-id"
	self := &ticket.Ticket{ID: "self", TicketTrackerID: "trk", Description: "aa.go bb.go cc.go dd.go ee.go ff.go gg.go hh.go ii.go jj.go"}
	peer := ticket.Ticket{ID: peerID, Status: ticket.StatusInProgress}
	move := &recordingMove{}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == self.ID {
				cp := *self
				return &cp, nil
			}
			if id == peerID {
				cp := peer
				return &cp, nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{*self, peer}, nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) { return "rel-1", nil },
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{
				Repository: vcs.Repository{ID: "repo-1", FullName: "acme/app", InstallationID: "inst-1"},
			}}, nil
		},
	}
	installations := &testutil.MockVCSInstallationRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.Installation, error) {
			return &vcs.Installation{ID: id, InstallationRID: "12345"}, nil
		},
	}
	provider := &testutil.MockVCSProvider{
		ListOpenPullRequestsFn: func(_ context.Context, _, _ string, _ output.ListOpenPROpts) ([]vcs.PullRequest, error) {
			return []vcs.PullRequest{{Number: 1, HeadBranch: "naoki/exec/" + peerID + "/1"}}, nil
		},
		ListPRFilesFn: func(_ context.Context, _, _ string, _ int) ([]vcs.PRFile, error) {
			return []vcs.PRFile{{Filename: "aa.go"}, {Filename: "bb.go"}, {Filename: "cc.go"}, {Filename: "dd.go"}}, nil
		},
	}
	vcsReg := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(_ context.Context, _ string) (output.VCSProvider, error) { return provider, nil },
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{
		Tickets: tickets, Trackers: trackers, Links: links,
		Installations: installations, VCS: vcsReg, TicketMove: move,
	})
	blocker, err := svc.PostPublishCheck(context.Background(), "org", self.ID, "job-1", []string{"aa.go", "bb.go", "cc.go", "dd.go"})
	if err != nil {
		t.Fatal(err)
	}
	if blocker == nil {
		t.Fatal("expected blocker")
	}
	if len(move.moves) != 1 {
		t.Fatalf("moves = %+v", move.moves)
	}
}

func TestBeforeMoveToInProgress_BlocksOnConflict(t *testing.T) {
	move := &recordingMove{}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == "dep" {
				return &ticket.Ticket{ID: "dep", TicketTrackerID: "trk", Description: "depends on NK-77"}, nil
			}
			if id == "peer" {
				return openBlocker(id), nil
			}
			return nil, nil
		},
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, _ []ticket.Status) ([]ticket.Ticket, error) {
			return []ticket.Ticket{
				{ID: "dep", TicketTrackerID: "trk", Description: "depends on NK-77"},
				{ID: "peer", Name: "NK-77", Status: ticket.StatusInProgress, TicketTrackerID: "trk"},
			}, nil
		},
		AddRelationFn: func(_ context.Context, _ ticket.Relation) (string, error) { return "rel-1", nil },
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "trk", ProjectID: "proj", OrganizationID: "org"}, nil
		},
	}
	svc := dependencyanalyzer.New(dependencyanalyzer.Deps{Tickets: tickets, Trackers: trackers, TicketMove: move})
	err := svc.BeforeMoveToInProgress(context.Background(), "org", "dep")
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, dependencyanalyzer.ErrDependencyConflict) {
		t.Fatalf("err = %v", err)
	}
}
