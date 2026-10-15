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
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/prompt"
	"naokiagents/service/core/application/library/memory/repoprofile"
	"naokiagents/service/core/application/library/memory/stacktags"
	"naokiagents/service/core/application/services/memory/memoryuse"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

// Audience is the agent kind this service speaks for.
const Audience = "naokifile"

const sessionAudience = "session"

// MaxActiveNotes is how many live notes one repository keeps; past it the
// oldest lesson is archived to make room. Profile sections do not count: they
// are bounded by their catalogue (one live note per title) and must not push
// lessons out.
const MaxActiveNotes = 40

// Why a lesson was not written.
const (
	ReasonNotLinked  = "repository is not linked to the organization"
	ReasonSensitive  = "text still looks sensitive after scrubbing"
	ReasonDuplicate  = "an identical note already exists"
	ReasonIncomplete = "lesson is missing its scope, job, title or body"
	// ReasonUnknownSection: a profile section whose title is not in the catalogue.
	ReasonUnknownSection = "not a repository profile section"
)

type Service struct {
	agent    interfaces.AgentMemoryService
	platform output.PlatformNoteReader
	org      output.OrgNoteRepository
	links    output.VCSRepositoryLinkLookup
	now      func() time.Time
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
	return &Service{agent: agent, platform: platform, org: org, links: links, now: time.Now, scrubFloor: memory.Sensitive}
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
	var repoMap, repoDoc *prompt.RepositoryEntry
	for _, ref := range loaded.Org {
		if ref.Kind != string(memory.NoteMap) && ref.Title != "What the repository's agent docs say" {
			continue
		}
		n, err := s.org.Get(ctx, scope.OrganizationID, ref.ID)
		if err != nil {
			return "", fmt.Errorf("repository prompt note %s: %w", ref.ID, err)
		}
		if n == nil || n.RepositoryID != scope.RepositoryID || !visibleToRepository(*n, scope.RepositoryID) {
			continue
		}
		entry := &prompt.RepositoryEntry{ID: n.ID, Anchor: n.Anchor, Body: n.Body}
		if n.Kind == memory.NoteMap {
			repoMap = entry
		} else if n.Origin == memory.OriginRepoDoc {
			repoDoc = entry
		}
	}
	return prompt.SectionWithRepository(entries, visibleRefs(loaded.Org), repoDoc, repoMap), nil
}

// PromptNoteIDs identifies the repository-owned bodies Section places in the
// prompt. The runner records their use in its one end-of-run batch.
func (s *Service) PromptNoteIDs(ctx context.Context, scope interfaces.NaokifileMemoryScope) ([]string, error) {
	if err := checkScope(scope); err != nil {
		return nil, err
	}
	refs, err := s.org.ListIndex(ctx, scope.OrganizationID, memory.OrgScope{RepositoryID: scope.RepositoryID, Audience: Audience})
	if err != nil {
		return nil, fmt.Errorf("list repository notes: %w", err)
	}
	var ids []string
	for _, ref := range refs {
		if ref.Kind != string(memory.NoteMap) && ref.Title != "What the repository's agent docs say" {
			continue
		}
		n, err := s.org.Get(ctx, scope.OrganizationID, ref.ID)
		if err != nil {
			return nil, fmt.Errorf("read repository prompt note: %w", err)
		}
		if n != nil && n.RepositoryID == scope.RepositoryID && visibleToRepository(*n, scope.RepositoryID) {
			ids = append(ids, n.ID)
		}
	}
	return ids, nil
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
	org = visibleRefs(org)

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
		if repoprofile.IsObsolete(n.Tags) || !visibleToRepository(*n, scope.RepositoryID) {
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
	return s.record(ctx, recordRequest{
		scope: req.Scope, jobID: req.JobID, kind: memory.NoteLesson, title: req.Title,
		body: req.Body, anchor: req.Anchor, tags: req.Tags, knownSecrets: req.KnownSecrets,
		replaces: append([]string{req.Title}, req.Replaces...),
	})
}

// RecordRepositoryMap persists what the agent learned while exploring. The
// repository documentation is stored separately because it is the repository's
// claim, not an instruction for this agent.
func (s *Service) RecordRepositoryMap(ctx context.Context, req interfaces.NaokifileRepositoryMapRequest) (interfaces.NaokifileRepositoryMapResult, error) {
	if checkScope(req.Scope) != nil || strings.TrimSpace(req.JobID) == "" || strings.TrimSpace(req.Map) == "" {
		return interfaces.NaokifileRepositoryMapResult{Map: interfaces.NaokifileLessonResult{Reason: ReasonIncomplete}}, nil
	}
	mapResult, err := s.record(ctx, recordRequest{
		scope: req.Scope, jobID: req.JobID, kind: memory.NoteMap, title: "Repository map", body: req.Map,
		anchor: req.Anchor, tags: req.Tags, knownSecrets: req.KnownSecrets, audience: []string{Audience, sessionAudience}, replaceMap: true,
	})
	if err != nil || strings.TrimSpace(req.RepoDocsSummary) == "" {
		return interfaces.NaokifileRepositoryMapResult{Map: mapResult}, err
	}
	docResult, err := s.record(ctx, recordRequest{
		scope: req.Scope, jobID: req.JobID, kind: memory.NoteFact, title: "What the repository's agent docs say",
		body: req.RepoDocsSummary, anchor: req.Anchor, tags: req.Tags, knownSecrets: req.KnownSecrets,
		origin: memory.OriginRepoDoc, trust: memory.TrustRepoDoc, audience: []string{Audience, sessionAudience}, replaces: []string{"What the repository's agent docs say"},
	})
	return interfaces.NaokifileRepositoryMapResult{Map: mapResult, RepoDoc: docResult}, err
}

type recordRequest struct {
	scope                        interfaces.NaokifileMemoryScope
	jobID                        string
	kind                         memory.NoteKind
	title, body, anchor          string
	tags, knownSecrets, replaces []string
	audience                     []string
	origin                       memory.NoteOrigin
	trust                        int
	replaceMap                   bool
	// profile marks a profile section: it replaces its own title and never
	// archives another note to make room.
	profile bool
}

func (s *Service) record(ctx context.Context, req recordRequest) (interfaces.NaokifileLessonResult, error) {
	if checkScope(req.scope) != nil || strings.TrimSpace(req.jobID) == "" || strings.TrimSpace(req.title) == "" || strings.TrimSpace(req.body) == "" {
		return interfaces.NaokifileLessonResult{Reason: ReasonIncomplete}, nil
	}
	org, repo := req.scope.OrganizationID, req.scope.RepositoryID
	linked, err := s.links.ListOrganizationIDsByRepositoryID(ctx, repo)
	if err != nil {
		return interfaces.NaokifileLessonResult{}, fmt.Errorf("check repository link: %w", err)
	}
	if !slices.Contains(linked, org) {
		return interfaces.NaokifileLessonResult{Reason: ReasonNotLinked}, nil
	}
	body, _ := memory.Scrub(req.body, req.knownSecrets...)
	if s.scrubFloor(body) {
		return interfaces.NaokifileLessonResult{Reason: ReasonSensitive}, nil
	}
	tags := slices.Clone(req.tags)
	if len(tags) > stacktags.Max {
		tags = tags[:stacktags.Max]
	}
	origin, trust := req.origin, req.trust
	if origin == "" {
		origin, trust = memory.OriginAgent, memory.TrustFull
	}
	audience := req.audience
	if len(audience) == 0 {
		audience = []string{Audience}
	}
	note := memory.OrgNote{OrganizationID: org, RepositoryID: repo, Kind: req.kind, Status: memory.NoteActive,
		Audience: audience, Tags: tags, Title: req.title, Body: body, Origin: origin, Trust: trust,
		ContentHash: memory.ContentHash(req.title, body), Anchor: req.anchor, CreatedByJob: req.jobID,
		Sources: []memory.NoteSource{{Kind: memory.SourceJob, RefID: req.jobID}}}
	if err := note.Validate(); err != nil {
		return interfaces.NaokifileLessonResult{}, err
	}

	if req.replaceMap {
		refs, err := s.org.ListIndex(ctx, org, memory.OrgScope{RepositoryID: repo, Audience: Audience})
		if err != nil {
			return interfaces.NaokifileLessonResult{}, fmt.Errorf("list repository maps: %w", err)
		}
		for _, ref := range refs {
			if ref.Kind != string(memory.NoteMap) {
				continue
			}
			old, err := s.org.Get(ctx, org, ref.ID)
			if err != nil {
				return interfaces.NaokifileLessonResult{}, fmt.Errorf("read repository map: %w", err)
			}
			if old != nil && old.RepositoryID == repo && old.ContentHash == note.ContentHash {
				return interfaces.NaokifileLessonResult{Reason: ReasonDuplicate}, nil
			}
		}
	}
	replaced, err := s.makeRoom(ctx, org, repo, req.kind, req.replaces, req.replaceMap, req.profile)
	if err != nil {
		return interfaces.NaokifileLessonResult{}, err
	}
	id, err := s.org.Create(ctx, org, note)
	if errors.Is(err, memory.ErrDuplicateNote) {
		return interfaces.NaokifileLessonResult{Reason: ReasonDuplicate}, nil
	}
	if err != nil {
		return interfaces.NaokifileLessonResult{}, fmt.Errorf("create repository note: %w", err)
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
// that, archives its oldest lesson. Profile sections neither count toward the
// cap nor are archived for room, and writing one archives nothing for room.
func (s *Service) makeRoom(ctx context.Context, orgID, repoID string, kind memory.NoteKind, titles []string, replaceMap, profile bool) (replaced []string, err error) {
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
		if (r.Kind != string(kind) || !slices.Contains(titles, r.Title)) && !(replaceMap && r.Kind == string(memory.NoteMap)) {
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
	// The map's partial unique index requires its predecessor to be archived
	// before the new row exists. Supersede below then fills its audit link.
	if replaceMap {
		for _, id := range replaced {
			if err := s.org.Archive(ctx, orgID, id); err != nil && !errors.Is(err, memory.ErrNoteNotFound) {
				return nil, fmt.Errorf("archive previous map: %w", err)
			}
		}
	}

	live := 0
	for _, r := range refs {
		if !isProfileRef(r) && !slices.Contains(replaced, r.ID) {
			live++
		}
	}
	if profile || live < MaxActiveNotes {
		return replaced, nil
	}
	// refs are newest first: walk from the oldest end for a lesson of this repo.
	archiveOldest := func(lessonOnly bool) (bool, error) {
		for i := len(refs) - 1; i >= 0; i-- {
			r := refs[i]
			if (lessonOnly && r.Kind != string(memory.NoteLesson)) || isProfileRef(r) || slices.Contains(replaced, r.ID) {
				continue
			}
			ok, err := own(r.ID)
			if err != nil {
				return false, err
			}
			if !ok {
				continue
			}
			if err := s.org.Archive(ctx, orgID, r.ID); err != nil && !errors.Is(err, memory.ErrNoteNotFound) {
				return false, fmt.Errorf("archive oldest repository note: %w", err)
			}
			return true, nil
		}
		return false, nil
	}
	if found, err := archiveOldest(true); err != nil {
		return nil, err
	} else if !found {
		if _, err := archiveOldest(false); err != nil {
			return nil, err
		}
	}
	return replaced, nil
}

func (s *Service) RecordUse(ctx context.Context, scope interfaces.NaokifileMemoryScope, ids []string, outcome interfaces.NaokifileRunOutcome) error {
	if err := checkScope(scope); err != nil {
		return err
	}
	deltas := memoryuse.Deltas(ids, s.now())
	for i := range deltas {
		d := &deltas[i]
		switch outcome {
		case interfaces.NaokifileRunSucceeded:
			d.Helpful = 1
		case interfaces.NaokifileRunFailed:
			d.Harmful = 1
		}
	}
	if err := s.org.ApplyCounters(ctx, scope.OrganizationID, deltas); err != nil {
		return fmt.Errorf("record note use: %w", err)
	}
	return nil
}

func (s *Service) WantMap(ctx context.Context, scope interfaces.NaokifileMemoryScope, head string) (bool, error) {
	if err := checkScope(scope); err != nil {
		return false, err
	}
	refs, err := s.org.ListIndex(ctx, scope.OrganizationID, memory.OrgScope{RepositoryID: scope.RepositoryID, Audience: Audience})
	if err != nil {
		return false, fmt.Errorf("list repository notes: %w", err)
	}
	for _, ref := range refs {
		if ref.Kind != string(memory.NoteMap) {
			continue
		}
		n, err := s.org.Get(ctx, scope.OrganizationID, ref.ID)
		if err != nil {
			return false, fmt.Errorf("read repository map: %w", err)
		}
		if n == nil || n.RepositoryID != scope.RepositoryID || n.Status != memory.NoteActive {
			continue
		}
		return n.Anchor != head && n.CreatedAt.Before(s.now().Add(-14*24*time.Hour)), nil
	}
	return true, nil
}

// WantProfile: absent, or the newest section is stale (see repoprofile.Stale).
func (s *Service) WantProfile(ctx context.Context, scope interfaces.NaokifileMemoryScope, head string) (bool, error) {
	if err := checkScope(scope); err != nil {
		return false, err
	}
	refs, err := s.org.ListIndex(ctx, scope.OrganizationID, orgScope(scope))
	if err != nil {
		return false, fmt.Errorf("list repository notes: %w", err)
	}
	var newest *memory.OrgNote
	for _, ref := range refs {
		if !isProfileRef(ref) {
			continue
		}
		n, err := s.org.Get(ctx, scope.OrganizationID, ref.ID)
		if err != nil {
			return false, fmt.Errorf("read profile note: %w", err)
		}
		if n == nil || n.RepositoryID != scope.RepositoryID || n.Status != memory.NoteActive {
			continue
		}
		if newest == nil || n.CreatedAt.After(newest.CreatedAt) {
			newest = n
		}
	}
	if newest == nil {
		return true, nil
	}
	return repoprofile.Stale(newest.Anchor, head, newest.CreatedAt, s.now()), nil
}

// RecordRepositoryProfile writes the overview through the map's own path and
// each known section as a FACT for both agents, tagged with its section first
// so the stack tags never crowd it out. Every write goes through record: the
// link check, scrubbing and dedupe of a lesson.
func (s *Service) RecordRepositoryProfile(ctx context.Context, req interfaces.NaokifileRepositoryProfileRequest) (interfaces.NaokifileRepositoryProfileResult, error) {
	var out interfaces.NaokifileRepositoryProfileResult
	if checkScope(req.Scope) != nil || strings.TrimSpace(req.JobID) == "" {
		out.Map = interfaces.NaokifileLessonResult{Reason: ReasonIncomplete}
		return out, nil
	}
	var errs []error
	if strings.TrimSpace(req.Overview) != "" {
		res, err := s.RecordRepositoryMap(ctx, interfaces.NaokifileRepositoryMapRequest{Scope: req.Scope, JobID: req.JobID,
			Map: req.Overview, Anchor: req.Anchor, Tags: req.Tags, KnownSecrets: req.KnownSecrets})
		out.Map = res.Map
		if err != nil {
			errs = append(errs, fmt.Errorf("repository map: %w", err))
		}
	}
	for _, sec := range req.Sections {
		def, ok := repoprofile.ByTitle(sec.Title)
		if !ok {
			out.Sections = append(out.Sections, interfaces.NaokifileProfileSectionResult{Title: sec.Title,
				Result: interfaces.NaokifileLessonResult{Reason: ReasonUnknownSection}})
			continue
		}
		tags := append([]string{def.Tag()}, req.Tags...)
		res, err := s.record(ctx, recordRequest{
			scope: req.Scope, jobID: req.JobID, kind: memory.NoteFact, title: def.Title, body: sec.Body,
			anchor: req.Anchor, tags: tags, knownSecrets: req.KnownSecrets,
			audience: []string{Audience, sessionAudience}, replaces: []string{def.Title}, profile: true,
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", def.Title, err))
		}
		out.Sections = append(out.Sections, interfaces.NaokifileProfileSectionResult{Title: def.Title, Result: res})
	}
	return out, errors.Join(errs...)
}

func isProfileRef(r memory.NoteRef) bool {
	return r.Kind == string(memory.NoteFact) && repoprofile.IsProfile(r.Tags)
}

func visibleRefs(refs []memory.NoteRef) []memory.NoteRef {
	out := make([]memory.NoteRef, 0, len(refs))
	for _, ref := range refs {
		if !repoprofile.IsObsolete(ref.Tags) {
			out = append(out, ref)
		}
	}
	return out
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
