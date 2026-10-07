// Package naokifilememory is the NAOKIFILE agent's view of memory: the prompt
// section it starts with, the notes it searches and opens, and the lesson it
// leaves behind. Every org note access carries the job's organization.
package naokifilememory

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/application/library/memory/stacktags"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

// Audience is the agent kind this service speaks for.
const Audience = "naokifile"

// MaxActiveNotes is how many live notes one repository keeps; past it the
// oldest lesson is archived to make room.
const MaxActiveNotes = 40

// Why a lesson was not written.
const (
	ReasonNotLinked  = "repository is not linked to the organization"
	ReasonSensitive  = "text still looks sensitive after scrubbing"
	ReasonDuplicate  = "an identical note already exists"
	ReasonIncomplete = "lesson is missing its scope, job, title or body"
)

type Service struct {
	agent    interfaces.AgentMemoryService
	platform output.PlatformNoteReader
	org      output.OrgNoteRepository
	links    output.VCSRepositoryLinkLookup
	// scrubFloor reports whether text still looks sensitive; a field so a test
	// can force the refusal that Scrub's own masking makes unreachable.
	scrubFloor func(string) bool
}

var _ interfaces.NaokifileMemoryService = (*Service)(nil)

func NewService(
	agent interfaces.AgentMemoryService,
	platform output.PlatformNoteReader,
	org output.OrgNoteRepository,
	links output.VCSRepositoryLinkLookup,
) *Service {
	if agent == nil || platform == nil || org == nil || links == nil {
		panic("naokifilememory: agent memory, platform reader, org repository and link lookup are required")
	}
	return &Service{agent: agent, platform: platform, org: org, links: links, scrubFloor: memory.Sensitive}
}

func (s *Service) Section(ctx context.Context, scope interfaces.NaokifileMemoryScope, tags []string) (string, error) {
	if err := checkScope(scope); err != nil {
		return "", err
	}
	loaded, err := s.agent.Load(ctx, interfaces.AgentMemoryRequest{
		OrganizationID: scope.OrganizationID,
		RepositoryID:   scope.RepositoryID,
		Audience:       Audience,
		Tags:           tags,
	})
	if err != nil {
		return "", fmt.Errorf("load memory: %w", err)
	}

	var entries []prompt.PlatformEntry
	for _, ref := range bestPlatform(loaded.Platform, tags, prompt.MaxPlatform) {
		note, err := s.platform.Get(ctx, ref.ID)
		if err != nil {
			return "", fmt.Errorf("platform note %s: %w", ref.ID, err)
		}
		if note == nil {
			continue
		}
		entries = append(entries, prompt.PlatformEntry{ID: note.ID, Tags: note.Tags, Title: note.Title, Body: note.Body})
	}
	return prompt.Section(entries, loaded.Org), nil
}

// bestPlatform keeps the refs that share tags with the repository, most shared
// first; without tags nothing matches, and the agent can still search.
func bestPlatform(refs []memory.NoteRef, tags []string, max int) []memory.NoteRef {
	type scored struct {
		ref   memory.NoteRef
		score int
	}
	var ranked []scored
	for _, r := range refs {
		n := 0
		for _, t := range r.Tags {
			if slices.Contains(tags, t) {
				n++
			}
		}
		if n > 0 {
			ranked = append(ranked, scored{r, n})
		}
	}
	slices.SortStableFunc(ranked, func(a, b scored) int { return b.score - a.score })
	if len(ranked) > max {
		ranked = ranked[:max]
	}
	out := make([]memory.NoteRef, len(ranked))
	for i, r := range ranked {
		out[i] = r.ref
	}
	return out
}

func (s *Service) Search(ctx context.Context, scope interfaces.NaokifileMemoryScope, query string, tags []string) ([]interfaces.NaokifileMemoryHit, error) {
	if err := checkScope(scope); err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("%w: query is required", memory.ErrInvalid)
	}
	limit := interfaces.NaokifileSearchLimit
	platform, err := s.platform.Search(ctx, query, tags, limit)
	if err != nil {
		return nil, fmt.Errorf("search platform notes: %w", err)
	}
	org, err := s.org.Search(ctx, scope.OrganizationID, orgScope(scope), query, tags, limit)
	if err != nil {
		return nil, fmt.Errorf("search org notes: %w", err)
	}

	// Alternate the two owners so a long list from one cannot hide the other.
	var hits []interfaces.NaokifileMemoryHit
	for i := 0; len(hits) < limit && (i < len(platform) || i < len(org)); i++ {
		if i < len(platform) {
			hits = append(hits, interfaces.NaokifileMemoryHit{ID: platform[i].ID, Scope: interfaces.NaokifileScopePlatform, Title: platform[i].Title})
		}
		if i < len(org) && len(hits) < limit {
			hits = append(hits, interfaces.NaokifileMemoryHit{ID: org[i].ID, Scope: interfaces.NaokifileScopeRepo, Title: org[i].Title})
		}
	}
	return hits, nil
}

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (s *Service) Read(ctx context.Context, scope interfaces.NaokifileMemoryScope, id string) (interfaces.NaokifileMemoryNote, error) {
	if err := checkScope(scope); err != nil {
		return interfaces.NaokifileMemoryNote{}, err
	}
	id = strings.TrimSpace(id)
	if !uuidShape.MatchString(id) {
		return interfaces.NaokifileMemoryNote{}, memory.ErrNoteNotFound
	}

	n, err := s.org.Get(ctx, scope.OrganizationID, id)
	if err != nil {
		return interfaces.NaokifileMemoryNote{}, fmt.Errorf("read org note: %w", err)
	}
	if n != nil {
		if !visibleToRepository(*n, scope.RepositoryID) {
			return interfaces.NaokifileMemoryNote{}, memory.ErrNoteNotFound
		}
		return interfaces.NaokifileMemoryNote{ID: n.ID, Scope: interfaces.NaokifileScopeRepo, Title: n.Title, Body: n.Body, Tags: n.Tags}, nil
	}

	p, err := s.platform.Get(ctx, id)
	if err != nil {
		return interfaces.NaokifileMemoryNote{}, fmt.Errorf("read platform note: %w", err)
	}
	if p == nil || !forAudience(p.Audience) {
		return interfaces.NaokifileMemoryNote{}, memory.ErrNoteNotFound
	}
	return interfaces.NaokifileMemoryNote{ID: p.ID, Scope: interfaces.NaokifileScopePlatform, Title: p.Title, Body: p.Body, Tags: p.Tags}, nil
}

// visibleToRepository: live, for this agent, and org-wide or about this repo
// (notes of one project are not part of a repository run).
func visibleToRepository(n memory.OrgNote, repositoryID string) bool {
	return n.Status == memory.NoteActive &&
		n.ProjectID == "" &&
		(n.RepositoryID == "" || n.RepositoryID == repositoryID) &&
		forAudience(n.Audience)
}

func forAudience(audience []string) bool {
	return len(audience) == 0 || slices.Contains(audience, Audience)
}

func (s *Service) RecordLesson(ctx context.Context, req interfaces.NaokifileLessonRequest) (interfaces.NaokifileLessonResult, error) {
	if checkScope(req.Scope) != nil || strings.TrimSpace(req.JobID) == "" ||
		strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Body) == "" {
		return interfaces.NaokifileLessonResult{Reason: ReasonIncomplete}, nil
	}
	org, repo := req.Scope.OrganizationID, req.Scope.RepositoryID

	// The job's organization is a claim; the link is the proof. A repository is a
	// global row, so a note is only written for an org that actually has it.
	linked, err := s.links.ListOrganizationIDsByRepositoryID(ctx, repo)
	if err != nil {
		return interfaces.NaokifileLessonResult{}, fmt.Errorf("check repository link: %w", err)
	}
	if !slices.Contains(linked, org) {
		return interfaces.NaokifileLessonResult{Reason: ReasonNotLinked}, nil
	}

	body, _ := memory.Scrub(req.Body, req.KnownSecrets...)
	if s.scrubFloor(body) {
		return interfaces.NaokifileLessonResult{Reason: ReasonSensitive}, nil
	}

	tags := slices.Clone(req.Tags)
	if len(tags) > stacktags.Max {
		tags = tags[:stacktags.Max]
	}
	note := memory.OrgNote{
		OrganizationID: org,
		RepositoryID:   repo,
		Kind:           memory.NoteLesson,
		Status:         memory.NoteActive,
		Audience:       []string{Audience},
		Tags:           tags,
		Title:          req.Title,
		Body:           body,
		Origin:         memory.OriginAgent,
		Trust:          memory.TrustFull,
		ContentHash:    memory.ContentHash(req.Title, body),
		Anchor:         req.Anchor,
		CreatedByJob:   req.JobID,
		Sources:        []memory.NoteSource{{Kind: memory.SourceJob, RefID: req.JobID}},
	}
	if err := note.Validate(); err != nil {
		return interfaces.NaokifileLessonResult{}, err
	}

	replaced, err := s.makeRoom(ctx, org, repo, append([]string{req.Title}, req.Replaces...))
	if err != nil {
		return interfaces.NaokifileLessonResult{}, err
	}
	id, err := s.org.Create(ctx, org, note)
	if errors.Is(err, memory.ErrDuplicateNote) {
		return interfaces.NaokifileLessonResult{Reason: ReasonDuplicate}, nil
	}
	if err != nil {
		return interfaces.NaokifileLessonResult{}, fmt.Errorf("create lesson: %w", err)
	}
	for _, old := range replaced {
		if err := s.org.Supersede(ctx, org, old, id); err != nil && !errors.Is(err, memory.ErrNoteNotFound) {
			return interfaces.NaokifileLessonResult{Written: true, NoteID: id}, fmt.Errorf("supersede %s: %w", old, err)
		}
	}
	return interfaces.NaokifileLessonResult{Written: true, NoteID: id}, nil
}

// makeRoom returns the live lessons of this repository with one of titles (the
// new one replaces them) and, when the repository is at the cap even after
// that, archives its oldest lesson.
func (s *Service) makeRoom(ctx context.Context, orgID, repoID string, titles []string) (replaced []string, err error) {
	refs, err := s.org.ListIndex(ctx, orgID, memory.OrgScope{RepositoryID: repoID, Audience: Audience})
	if err != nil {
		return nil, fmt.Errorf("list repository notes: %w", err)
	}

	own := func(id string) (bool, error) {
		n, err := s.org.Get(ctx, orgID, id)
		if err != nil {
			return false, fmt.Errorf("read note %s: %w", id, err)
		}
		return n != nil && n.RepositoryID == repoID && n.Status == memory.NoteActive, nil
	}

	for _, r := range refs {
		if r.Kind != string(memory.NoteLesson) || !slices.Contains(titles, r.Title) {
			continue
		}
		ok, err := own(r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			replaced = append(replaced, r.ID)
		}
	}

	if len(refs)-len(replaced) < MaxActiveNotes {
		return replaced, nil
	}
	// refs are newest first: walk from the oldest end for a lesson of this repo.
	for i := len(refs) - 1; i >= 0; i-- {
		r := refs[i]
		if r.Kind != string(memory.NoteLesson) || slices.Contains(replaced, r.ID) {
			continue
		}
		ok, err := own(r.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if err := s.org.Archive(ctx, orgID, r.ID); err != nil && !errors.Is(err, memory.ErrNoteNotFound) {
			return nil, fmt.Errorf("archive oldest lesson: %w", err)
		}
		break
	}
	return replaced, nil
}

func orgScope(scope interfaces.NaokifileMemoryScope) memory.OrgScope {
	return memory.OrgScope{RepositoryID: scope.RepositoryID, Audience: Audience}
}

func checkScope(scope interfaces.NaokifileMemoryScope) error {
	if strings.TrimSpace(scope.OrganizationID) == "" || strings.TrimSpace(scope.RepositoryID) == "" {
		return fmt.Errorf("%w: organization and repository are required", memory.ErrInvalid)
	}
	return nil
}
