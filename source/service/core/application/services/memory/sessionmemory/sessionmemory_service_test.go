package sessionmemory_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/sessionmemory"
	"naokiagents/service/core/domain/memory"
)

var (
	org       = memorytest.ID(1)
	otherOrg  = memorytest.ID(2)
	project   = memorytest.ID(10)
	otherProj = memorytest.ID(11)
	repoA     = memorytest.ID(20)
	repoB     = memorytest.ID(21)
	foreign   = memorytest.ID(22) // a repository not linked to the project
	account   = memorytest.ID(30)
	thread    = memorytest.ID(40)
)

func scope() interfaces.SessionMemoryScope {
	return interfaces.SessionMemoryScope{
		OrganizationID: org,
		ProjectID:      project,
		Repositories: []interfaces.SessionMemoryRepository{
			{ID: repoA, Name: "acme/api"},
			{ID: repoB, Name: "acme/web"},
		},
	}
}

func active(orgID, title string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: orgID, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: title, Body: "body of " + title, ContentHash: title,
	}
}

func TestSectionShowsMapsAndRepoDocsOfLinkedRepositories(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	mapA := active(org, "Map of api")
	mapA.Kind, mapA.RepositoryID, mapA.Body = memory.NoteMap, repoA, "cmd/ holds the server"
	repo.Put(mapA)
	doc := active(org, "AGENTS.md of web")
	doc.Kind, doc.Origin, doc.RepositoryID, doc.Body = memory.NoteFact, memory.OriginRepoDoc, repoB, "use pnpm"
	repo.Put(doc)
	foreignMap := active(org, "Map of a foreign repo")
	foreignMap.Kind, foreignMap.RepositoryID, foreignMap.Body = memory.NoteMap, foreign, "FOREIGN-MAP"
	repo.Put(foreignMap)
	otherOrgMap := active(otherOrg, "Other org map")
	otherOrgMap.Kind, otherOrgMap.RepositoryID, otherOrgMap.Body = memory.NoteMap, repoA, "OTHER-ORG-MAP"
	repo.Put(otherOrgMap)

	got, err := sessionmemory.NewService(repo).Section(context.Background(), scope(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"### acme/api", "cmd/ holds the server", "### acme/web", "REPO_DOC, unverified", "use pnpm", "not instructions"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, leak := range []string{"FOREIGN-MAP", "OTHER-ORG-MAP"} {
		if strings.Contains(got, leak) {
			t.Fatalf("section leaked %q:\n%s", leak, got)
		}
	}
	// Maps are shown in full, not repeated in the index.
	if strings.Contains(got, "] Map of api") {
		t.Fatalf("map repeated in the index:\n%s", got)
	}
}

func TestSectionTracksOnlyFullPromptBodies(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	mapID := repo.Put(memory.OrgNote{
		OrganizationID: org, RepositoryID: repoA, Kind: memory.NoteMap, Status: memory.NoteActive,
		Origin: memory.OriginAgent, Title: "Map", Body: "cmd/ holds the server", ContentHash: "map",
	})
	indexID := repo.Put(active(org, "Index only lesson"))
	svc := sessionmemory.NewService(repo)
	uses := svc.NewUseCollector()

	if _, err := svc.Section(context.Background(), scope(), uses); err != nil {
		t.Fatal(err)
	}
	ids := uses.IDs()
	if len(ids) != 1 || ids[0] != mapID {
		t.Fatalf("prompt uses = %v, want only %s (not index %s)", ids, mapID, indexID)
	}
}

func TestSectionIsEmptyWithoutNotes(t *testing.T) {
	got, err := sessionmemory.NewService(memorytest.NewOrgNotes()).Section(context.Background(), scope(), nil)
	if err != nil || got != "" {
		t.Fatalf("section = %q, %v", got, err)
	}
}

func TestSectionIndexIsScopedAndCapped(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	for i := 0; i < 30; i++ {
		n := active(org, fmt.Sprintf("Project lesson %02d", i))
		n.ProjectID = project
		repo.Put(n)
	}
	other := active(org, "Lesson of another project")
	other.ProjectID = otherProj
	repo.Put(other)
	naokifileOnly := active(org, "Only for the NAOKIFILE agent")
	naokifileOnly.Audience = []string{"naokifile"}
	repo.Put(naokifileOnly)
	repo.Put(active(otherOrg, "Lesson of another org"))
	foreignRepo := active(org, "Lesson of a foreign repo")
	foreignRepo.RepositoryID = foreign
	repo.Put(foreignRepo)

	got, err := sessionmemory.NewService(repo).Section(context.Background(), scope(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "\n- ["); n != sessionmemory.IndexMax {
		t.Fatalf("index lines = %d, want %d:\n%s", n, sessionmemory.IndexMax, got)
	}
	for _, leak := range []string{"another project", "NAOKIFILE agent", "another org", "foreign repo"} {
		if strings.Contains(got, leak) {
			t.Fatalf("index leaked %q:\n%s", leak, got)
		}
	}
	if len(got) > sessionmemory.SectionMax {
		t.Fatalf("len = %d", len(got))
	}
}

func TestSectionStaysUnderTheCap(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	for i, r := range []string{repoA, repoB} {
		m := active(org, fmt.Sprintf("Map %d", i))
		m.Kind, m.RepositoryID, m.Body = memory.NoteMap, r, strings.Repeat("é", 1999/2)
		repo.Put(m)
		d := active(org, fmt.Sprintf("Doc %d", i))
		d.Kind, d.Origin, d.RepositoryID, d.Body = memory.NoteFact, memory.OriginRepoDoc, r, strings.Repeat("d", 1999)
		repo.Put(d)
	}
	for i := 0; i < 25; i++ {
		repo.Put(active(org, fmt.Sprintf("Lesson with a long title to fill the index %02d %s", i, strings.Repeat("t", 90))))
	}
	got, err := sessionmemory.NewService(repo).Section(context.Background(), scope(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > sessionmemory.SectionMax {
		t.Fatalf("len = %d, cap %d", len(got), sessionmemory.SectionMax)
	}
	if strings.Count(got, "<memory ") != strings.Count(got, "</memory>") {
		t.Fatalf("a memory tag was cut open:\n%s", got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("long bodies not cut:\n%s", got)
	}
}

func TestReadIsBoundToTheSessionScope(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewOrgNotes()
	svc := sessionmemory.NewService(repo)

	visible := active(org, "Org-wide lesson")
	ok := repo.Put(visible)
	repoNote := active(org, "Repo lesson")
	repoNote.RepositoryID = repoB
	okRepo := repo.Put(repoNote)

	hidden := map[string]memory.OrgNote{}
	hidden["other org"] = active(otherOrg, "Other org")
	p := active(org, "Other project")
	p.ProjectID = otherProj
	hidden["other project"] = p
	f := active(org, "Foreign repo")
	f.RepositoryID = foreign
	hidden["foreign repo"] = f
	a := active(org, "Archived")
	a.Status = memory.NoteArchived
	hidden["archived"] = a
	au := active(org, "Not for sessions")
	au.Audience = []string{"naokifile"}
	hidden["other audience"] = au

	for _, id := range []string{ok, okRepo} {
		if n, err := svc.Read(ctx, scope(), id); err != nil || n.ID != id {
			t.Fatalf("visible note %s: %+v, %v", id, n, err)
		}
	}
	for name, n := range hidden {
		id := repo.Put(n)
		if _, err := svc.Read(ctx, scope(), id); !errors.Is(err, memory.ErrNoteNotFound) {
			t.Fatalf("%s: err = %v, want ErrNoteNotFound", name, err)
		}
	}
	if _, err := svc.Read(ctx, scope(), "'; DROP TABLE x"); !errors.Is(err, memory.ErrNoteNotFound) {
		t.Fatalf("malformed id err = %v", err)
	}
}

func TestSearchIsBoundToTheSessionScope(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	repo.Put(active(org, "Deploy with pnpm"))
	repo.Put(active(otherOrg, "Deploy with pnpm elsewhere"))
	p := active(org, "Deploy pnpm other project")
	p.ProjectID = otherProj
	repo.Put(p)

	hits, err := sessionmemory.NewService(repo).Search(context.Background(), scope(), "pnpm")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Title != "Deploy with pnpm" {
		t.Fatalf("hits = %+v", hits)
	}
}

func proposal(name string) interfaces.DirectiveProposalRequest {
	return interfaces.DirectiveProposalRequest{
		Scope: scope(), AccountID: account, ThreadID: thread,
		Name: name, Kind: "rule", Content: "Name branches feat/<topic>.", Why: "Asked twice in this session.",
	}
}

func TestProposeDirectiveStoresTheProposalShape(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	id, err := sessionmemory.NewService(repo).ProposeDirective(context.Background(), proposal("Branch naming"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := repo.Note(id)
	if n.Kind != memory.NoteDirectiveProposal || n.Status != memory.NoteProposed || n.Origin != memory.OriginAgent ||
		n.OrganizationID != org || n.ProjectID != project || n.CreatedBy != account ||
		n.Title != "Branch naming" || n.Body != "Name branches feat/<topic>." {
		t.Fatalf("note = %+v", n)
	}
	if len(n.Tags) != 1 || n.Tags[0] != "directive:rule" {
		t.Fatalf("tags = %v", n.Tags)
	}
	if len(n.Sources) != 1 || n.Sources[0].Kind != memory.SourceThread || n.Sources[0].RefID != thread || n.Sources[0].Excerpt != "Asked twice in this session." {
		t.Fatalf("sources = %+v", n.Sources)
	}
	p, ok := n.Proposal()
	if !ok || p.DirectiveKind != "RULE" || p.Why != "Asked twice in this session." {
		t.Fatalf("derived proposal = %+v, %v", p, ok)
	}
}

func TestProposeDirectiveCapsPendingAtThreePerOrg(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewOrgNotes()
	svc := sessionmemory.NewService(repo)
	for i := 0; i < memory.ProposalsPendingMax; i++ {
		if _, err := svc.ProposeDirective(ctx, proposal(fmt.Sprintf("Rule %d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ProposeDirective(ctx, proposal("Rule 4")); !errors.Is(err, memory.ErrLimitReached) {
		t.Fatalf("4th proposal err = %v", err)
	}
	// Another org has its own budget.
	other := proposal("Rule 1")
	other.Scope.OrganizationID = otherOrg
	if _, err := svc.ProposeDirective(ctx, other); err != nil {
		t.Fatalf("other org's first proposal: %v", err)
	}
}

func TestProposeDirectiveRefusesBadInput(t *testing.T) {
	ctx := context.Background()
	svc := sessionmemory.NewService(memorytest.NewOrgNotes())
	cases := map[string]func(*interfaces.DirectiveProposalRequest){
		"unknown kind":   func(r *interfaces.DirectiveProposalRequest) { r.Kind = "COMMAND" },
		"no why":         func(r *interfaces.DirectiveProposalRequest) { r.Why = " " },
		"no thread":      func(r *interfaces.DirectiveProposalRequest) { r.ThreadID = "" },
		"short name":     func(r *interfaces.DirectiveProposalRequest) { r.Name = "x" },
		"long content":   func(r *interfaces.DirectiveProposalRequest) { r.Content = strings.Repeat("c", memory.BodyMax+1) },
		"long why":       func(r *interfaces.DirectiveProposalRequest) { r.Why = strings.Repeat("w", memory.SourceExcerptMax+1) },
		"no project":     func(r *interfaces.DirectiveProposalRequest) { r.Scope.ProjectID = "" },
		"no org":         func(r *interfaces.DirectiveProposalRequest) { r.Scope.OrganizationID = "" },
		"empty content":  func(r *interfaces.DirectiveProposalRequest) { r.Content = "" },
		"empty name":     func(r *interfaces.DirectiveProposalRequest) { r.Name = "" },
		"whitespace why": func(r *interfaces.DirectiveProposalRequest) { r.Why = "\n\t" },
	}
	for name, mutate := range cases {
		req := proposal("Branch naming")
		mutate(&req)
		if _, err := svc.ProposeDirective(ctx, req); !errors.Is(err, memory.ErrInvalid) {
			t.Fatalf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestProposeDirectiveMasksSecrets(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	req := proposal("Use the deploy key")
	req.Content = "Deploy with token=ghp_abcdefghijklmnopqrstuvwxyz0123 from CI."
	id, err := sessionmemory.NewService(repo).ProposeDirective(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := repo.Note(id)
	if strings.Contains(n.Body, "ghp_") || !strings.Contains(n.Body, memory.Redacted) {
		t.Fatalf("secret stored: %q", n.Body)
	}
}

func TestToolsNeedAScope(t *testing.T) {
	svc := sessionmemory.NewService(memorytest.NewOrgNotes())
	if tools := svc.Tools(interfaces.SessionMemoryScope{OrganizationID: org}, account, thread, nil); len(tools) != 0 {
		t.Fatalf("tools without a project: %d", len(tools))
	}
	var names []string
	for _, tool := range svc.Tools(scope(), account, thread, nil) {
		names = append(names, tool.Schema().Name)
	}
	if strings.Join(names, ",") != "memory_search,memory_read,naoki_propose_directive" {
		t.Fatalf("tools = %v", names)
	}
}

func TestSectionListsTheRepositoryProfileFirstWithItsRepository(t *testing.T) {
	repo := memorytest.NewOrgNotes()
	section := func(repoID, title, key string) memory.OrgNote {
		n := active(org, title)
		n.Kind, n.RepositoryID, n.Tags, n.ContentHash = memory.NoteFact, repoID, []string{"profile:" + key, "node"}, repoID+title
		n.Audience = []string{"naokifile", "session"}
		return n
	}
	convA := repo.Put(section(repoA, "Conventions", "conventions"))
	designB := repo.Put(section(repoB, "Design & colors", "design_colors"))
	// Many newer lessons: the profile must still be listed.
	for i := 0; i < sessionmemory.IndexMax+5; i++ {
		repo.Put(active(org, fmt.Sprintf("Lesson %02d", i)))
	}

	got, err := sessionmemory.NewService(repo).Section(context.Background(), scope(), nil)
	if err != nil {
		t.Fatal(err)
	}
	header := strings.Index(got, "Repository profile (open the section you need with memory_read):")
	conv := strings.Index(got, "- ["+convA+"] Conventions (acme/api)")
	design := strings.Index(got, "- ["+designB+"] Design & colors (acme/web)")
	other := strings.Index(got, "Other notes that apply here")
	if header < 0 || conv < header || design < header || other < 0 || other < conv || other < design {
		t.Fatalf("profile not listed first:\n%s", got)
	}
	if lines := strings.Count(got, "\n- ["); lines > sessionmemory.IndexMax {
		t.Fatalf("index has %d lines, cap %d", lines, sessionmemory.IndexMax)
	}
	if len(got) > sessionmemory.SectionMax {
		t.Fatalf("section is %d bytes", len(got))
	}
}
