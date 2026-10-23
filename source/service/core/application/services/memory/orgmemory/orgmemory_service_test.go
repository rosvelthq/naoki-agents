package orgmemory_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/orgmemory"
	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/application/usecases/testutil"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

var (
	org      = memorytest.ID(1)
	otherOrg = memorytest.ID(2)
	project  = memorytest.ID(10)
	admin    = memorytest.ID(30)
	thread   = memorytest.ID(40)
)

type fakeTx struct {
	committed, rolledBack bool
}

func (t *fakeTx) Commit() error   { t.committed = true; return nil }
func (t *fakeTx) Rollback() error { t.rolledBack = true; return nil }

type fakeTxManager struct{ last *fakeTx }

type txKey struct{}

func (m *fakeTxManager) Begin(ctx context.Context) (context.Context, output.Tx, error) {
	m.last = &fakeTx{}
	return context.WithValue(ctx, txKey{}, m.last), m.last, nil
}

type directives struct {
	drafts []orgmemory.DirectiveDraft
	inTx   bool
	err    error
}

func (d *directives) create(ctx context.Context, draft orgmemory.DirectiveDraft) (string, error) {
	d.inTx = ctx.Value(txKey{}) != nil
	if d.err != nil {
		return "", d.err
	}
	d.drafts = append(d.drafts, draft)
	return "directive-1", nil
}

type fixture struct {
	repo       *memorytest.OrgNotes
	directives *directives
	tx         *fakeTxManager
	svc        *orgmemory.Service
}

func newFixture() fixture {
	f := fixture{repo: memorytest.NewOrgNotes(), directives: &directives{}, tx: &fakeTxManager{}}
	f.svc = orgmemory.NewService(f.repo, f.directives.create, f.tx)
	return f
}

func lesson(orgID, title string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: title, Body: "body of " + title, ContentHash: memory.ContentHash(title, "body of "+title), Trust: 50,
	}
}

func proposalNote(orgID string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, ProjectID: project, Kind: memory.NoteDirectiveProposal, Status: memory.NoteProposed,
		Origin: memory.OriginAgent, Title: "Branch naming", Body: "Name branches feat/<topic>.",
		Tags: []string{"directive:convention"}, ContentHash: "p1",
		Sources: []memory.NoteSource{{Kind: memory.SourceThread, RefID: thread, Excerpt: "Asked twice."}},
	}
}

func ptr(s string) *string { return &s }

func TestEveryOperationOnAnotherOrgsNoteIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	foreignLesson := f.repo.Put(lesson(otherOrg, "Their lesson"))
	foreignProposal := f.repo.Put(proposalNote(otherOrg))
	archived := lesson(otherOrg, "Their archived lesson")
	archived.Status = memory.NoteArchived
	foreignArchived := f.repo.Put(archived)

	calls := map[string]func() error{
		"patch": func() error {
			_, err := f.svc.Patch(ctx, org, foreignLesson, interfaces.NoteEdit{Title: ptr("Mine now")})
			return err
		},
		"archive": func() error { _, err := f.svc.Archive(ctx, org, foreignLesson); return err },
		"restore": func() error { _, err := f.svc.Restore(ctx, org, foreignArchived); return err },
		"delete":  func() error { return f.svc.Delete(ctx, org, foreignLesson) },
		"approve": func() error {
			_, _, err := f.svc.Approve(ctx, org, admin, foreignProposal, interfaces.ProposalEdit{})
			return err
		},
		"reject": func() error { _, err := f.svc.Reject(ctx, org, foreignProposal); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, memory.ErrNoteNotFound) {
			t.Fatalf("%s: err = %v, want ErrNoteNotFound", name, err)
		}
	}
	if len(f.directives.drafts) != 0 {
		t.Fatal("a directive was created from another org's proposal")
	}
	if n, _ := f.repo.Note(foreignLesson); n.Title != "Their lesson" || n.Status != memory.NoteActive {
		t.Fatalf("another org's note changed: %+v", n)
	}
	views, err := f.svc.List(ctx, org, memory.OrgNoteFilter{})
	if err != nil || len(views) != 0 {
		t.Fatalf("list = %+v, %v", views, err)
	}
}

func TestListDefaultsToActiveAndJoinsNames(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	n := lesson(org, "Project lesson")
	n.ProjectID = project
	f.repo.ProjectNames[project] = "Storefront"
	f.repo.Put(n)
	f.repo.Put(proposalNote(org))

	views, err := f.svc.List(ctx, org, memory.OrgNoteFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].Note.Title != "Project lesson" || views[0].ProjectName != "Storefront" {
		t.Fatalf("views = %+v", views)
	}
}

func TestPatchScrubsAndMakesTheNoteHuman(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(lesson(org, "Deploy"))

	v, err := f.svc.Patch(ctx, org, id, interfaces.NoteEdit{Body: ptr("Deploy with password=hunter2hunter2 via make deploy")})
	if err != nil {
		t.Fatal(err)
	}
	n := v.Note
	if n.Origin != memory.OriginHuman || n.Trust != memory.TrustFull || n.Title != "Deploy" {
		t.Fatalf("note = %+v", n)
	}
	if strings.Contains(n.Body, "hunter2") || !strings.Contains(n.Body, memory.Redacted) {
		t.Fatalf("body not scrubbed: %q", n.Body)
	}
	if n.ContentHash != memory.ContentHash(n.Title, n.Body) {
		t.Fatal("content hash not recomputed")
	}
}

func TestPatchConflicts(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	f.repo.Put(lesson(org, "Existing"))
	id := f.repo.Put(lesson(org, "Other"))
	archived := lesson(org, "Archived")
	archived.Status = memory.NoteArchived
	archivedID := f.repo.Put(archived)
	proposalID := f.repo.Put(proposalNote(org))

	// Same content as another note: 409 material.
	if _, err := f.svc.Patch(ctx, org, id, interfaces.NoteEdit{Title: ptr("Existing"), Body: ptr("body of Existing")}); !errors.Is(err, memory.ErrDuplicateNote) {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := f.svc.Patch(ctx, org, archivedID, interfaces.NoteEdit{Title: ptr("Revived")}); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("archived err = %v", err)
	}
	if _, err := f.svc.Patch(ctx, org, proposalID, interfaces.NoteEdit{Title: ptr("Edited proposal")}); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("proposal err = %v", err)
	}
	if _, err := f.svc.Patch(ctx, org, id, interfaces.NoteEdit{}); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("empty edit err = %v", err)
	}
	if _, err := f.svc.Patch(ctx, org, id, interfaces.NoteEdit{Title: ptr("x")}); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("short title err = %v", err)
	}
}

func TestArchiveAndRestore(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(lesson(org, "Lesson"))

	v, err := f.svc.Archive(ctx, org, id)
	if err != nil || v.Note.Status != memory.NoteArchived || v.Note.ArchivedAt == nil {
		t.Fatalf("archive = %+v, %v", v, err)
	}
	if _, err := f.svc.Archive(ctx, org, id); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("archive twice err = %v", err)
	}
	v, err = f.svc.Restore(ctx, org, id)
	if err != nil || v.Note.Status != memory.NoteActive || v.Note.ArchivedAt != nil {
		t.Fatalf("restore = %+v, %v", v, err)
	}

	// A set-aside proposal comes back as PROPOSED; an approved one stays put.
	pid := f.repo.Put(proposalNote(org))
	if _, err := f.svc.Archive(ctx, org, pid); err != nil {
		t.Fatal(err)
	}
	if v, err := f.svc.Restore(ctx, org, pid); err != nil || v.Note.Status != memory.NoteProposed {
		t.Fatalf("restore proposal = %+v, %v", v, err)
	}
	approved := proposalNote(org)
	approved.ContentHash, approved.Status, approved.ApprovedBy = "p2", memory.NoteArchived, admin
	approvedID := f.repo.Put(approved)
	if _, err := f.svc.Restore(ctx, org, approvedID); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("restore approved err = %v", err)
	}
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(lesson(org, "Lesson"))
	if err := f.svc.Delete(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.repo.Note(id); ok {
		t.Fatal("note still there")
	}
	if err := f.svc.Delete(ctx, org, id); !errors.Is(err, memory.ErrNoteNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
}

func TestApproveCreatesTheDirectiveAndArchivesTheProposal(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(proposalNote(org))

	directiveID, v, err := f.svc.Approve(ctx, org, admin, id, interfaces.ProposalEdit{Content: ptr("Name branches feat/<topic> or fix/<topic>.")})
	if err != nil {
		t.Fatal(err)
	}
	if directiveID != "directive-1" {
		t.Fatalf("directive id = %q", directiveID)
	}
	if len(f.directives.drafts) != 1 {
		t.Fatalf("drafts = %+v", f.directives.drafts)
	}
	d := f.directives.drafts[0]
	if d.OrganizationID != org || d.Name != "Branch naming" || d.Content != "Name branches feat/<topic> or fix/<topic>." ||
		d.Description != "Asked twice." || d.Kind != organization.DirectiveConvention ||
		len(d.Rel.Projects) != 1 || d.Rel.Projects[0] != project {
		t.Fatalf("draft = %+v", d)
	}
	if !f.directives.inTx || !f.tx.last.committed {
		t.Fatalf("directive created outside the committed transaction (inTx=%v tx=%+v)", f.directives.inTx, f.tx.last)
	}
	if v.Note.Status != memory.NoteArchived || v.Note.ApprovedBy != admin {
		t.Fatalf("note = %+v", v.Note)
	}

	// Approving again is a conflict, and creates nothing.
	if _, _, err := f.svc.Approve(ctx, org, admin, id, interfaces.ProposalEdit{}); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("second approve err = %v", err)
	}
	if len(f.directives.drafts) != 1 {
		t.Fatal("second approve created a directive")
	}
}

func TestApprovedDirectiveReachesOnlyItsProjectSessionPrompt(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(proposalNote(org))
	if _, _, err := f.svc.Approve(ctx, org, admin, id, interfaces.ProposalEdit{}); err != nil {
		t.Fatal(err)
	}
	d := f.directives.drafts[0]
	resolver := promptresolver.NewService(nil, nil, &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(context.Context) ([]organization.Directive, error) {
			return []organization.Directive{{
				OrganizationID: d.OrganizationID, Name: d.Name, Kind: d.Kind, Content: d.Content, Rel: d.Rel,
			}}, nil
		},
	})
	r := sessionlib.Runtime{Directives: func(ctx context.Context, projectID string, repoLinkIDs []string) (string, error) {
		return resolver.ResolveDirectives(ctx, promptresolver.Input{ProjectID: projectID, RepoLinkIDs: repoLinkIDs})
	}}
	if got := r.SystemPrompt(ctx, admin, org, project, "ticket"); !strings.Contains(got, d.Content) {
		t.Fatalf("approved directive missing: %q", got)
	}
	if got := r.SystemPrompt(ctx, admin, org, memorytest.ID(11), "ticket"); got != sessionlib.BuildSystemPrompt(nil, "") {
		t.Fatalf("another project's directive changed the prompt: %q", got)
	}
}

func TestApproveWithoutProjectHasNoRel(t *testing.T) {
	f := newFixture()
	p := proposalNote(org)
	p.ProjectID = ""
	id := f.repo.Put(p)
	if _, _, err := f.svc.Approve(context.Background(), org, admin, id, interfaces.ProposalEdit{}); err != nil {
		t.Fatal(err)
	}
	if rel := f.directives.drafts[0].Rel; len(rel.Projects) != 0 {
		t.Fatalf("rel = %+v", rel)
	}
}

func TestApproveFailureLeavesTheProposalPending(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	id := f.repo.Put(proposalNote(org))
	f.directives.err = organization.ErrCatalogNameTaken

	if _, _, err := f.svc.Approve(ctx, org, admin, id, interfaces.ProposalEdit{}); !errors.Is(err, organization.ErrCatalogNameTaken) {
		t.Fatalf("err = %v", err)
	}
	if f.tx.last.committed || !f.tx.last.rolledBack {
		t.Fatalf("tx = %+v", f.tx.last)
	}
	if n, _ := f.repo.Note(id); n.Status != memory.NoteProposed || n.ApprovedBy != "" {
		t.Fatalf("note = %+v", n)
	}
}

func TestApproveAndRejectOnlyPendingProposals(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	lessonID := f.repo.Put(lesson(org, "Lesson"))
	if _, _, err := f.svc.Approve(ctx, org, admin, lessonID, interfaces.ProposalEdit{}); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("approve lesson err = %v", err)
	}
	if _, err := f.svc.Reject(ctx, org, lessonID); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("reject lesson err = %v", err)
	}

	id := f.repo.Put(proposalNote(org))
	v, err := f.svc.Reject(ctx, org, id)
	if err != nil || v.Note.Status != memory.NoteRejected {
		t.Fatalf("reject = %+v, %v", v, err)
	}
	if _, _, err := f.svc.Approve(ctx, org, admin, id, interfaces.ProposalEdit{}); !errors.Is(err, memory.ErrConflict) {
		t.Fatalf("approve rejected err = %v", err)
	}
	if len(f.directives.drafts) != 0 {
		t.Fatal("a directive was created")
	}
}

func TestApproveMasksSecretsInTheEdit(t *testing.T) {
	f := newFixture()
	id := f.repo.Put(proposalNote(org))
	// The scrubber masks this; the edited name is then still valid.
	_, _, err := f.svc.Approve(context.Background(), org, admin, id, interfaces.ProposalEdit{Content: ptr("api_key=abcdef123456 in CI")})
	if err != nil {
		t.Fatal(err)
	}
	if c := f.directives.drafts[0].Content; strings.Contains(c, "abcdef123456") {
		t.Fatalf("secret reached the directive: %q", c)
	}
}
