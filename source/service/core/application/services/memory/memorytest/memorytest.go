// Package memorytest holds in-memory memory repositories for tests. They keep
// the rules the Postgres repositories enforce that the services rely on:
// orgID/accountID on every call (another owner's note reads as missing), the
// scope filter, dedupe by content, one active map per repository and the cap
// on free user notes.
package memorytest

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

var (
	_ output.OrgNoteManagementRepository = (*OrgNotes)(nil)
	_ output.UserMemoryRepository        = (*UserNotes)(nil)
)

// ID returns the n-th test id, a valid uuid.
func ID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

var epoch = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

// OrgNotes is an in-memory output.OrgNoteManagementRepository.
type OrgNotes struct {
	mu    sync.Mutex
	notes map[string]memory.OrgNote
	seq   int
	// Names joined by List/GetView.
	ProjectNames    map[string]string
	RepositoryNames map[string]string
	// Err, when set, is returned by every call.
	Err error
}

func NewOrgNotes() *OrgNotes {
	return &OrgNotes{
		notes:           map[string]memory.OrgNote{},
		ProjectNames:    map[string]string{},
		RepositoryNames: map[string]string{},
	}
}

// Put stores n as is (filling id and times when empty) and returns its id;
// it bypasses validation so tests can seed any state.
func (r *OrgNotes) Put(n memory.OrgNote) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.put(n)
}

func (r *OrgNotes) put(n memory.OrgNote) string {
	r.seq++
	if n.ID == "" {
		n.ID = ID(1000 + r.seq)
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = epoch.Add(time.Duration(r.seq) * time.Minute)
	}
	if n.UpdatedAt.IsZero() {
		n.UpdatedAt = n.CreatedAt
	}
	if n.Trust == 0 {
		n.Trust = memory.DefaultTrust(n.Origin)
	}
	r.notes[n.ID] = n
	return n.ID
}

// Note returns the stored note whatever its org, for assertions.
func (r *OrgNotes) Note(id string) (memory.OrgNote, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.notes[id]
	return n, ok
}

func (r *OrgNotes) Create(_ context.Context, orgID string, n memory.OrgNote) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return "", r.Err
	}
	if orgID == "" || n.OrganizationID != orgID {
		return "", fmt.Errorf("%w: note organization does not match", memory.ErrInvalid)
	}
	if err := n.Validate(); err != nil {
		return "", err
	}
	if err := r.unique(n, ""); err != nil {
		return "", err
	}
	n.ID = ""
	return r.put(n), nil
}

// unique mirrors mem_org_memories_dedupe_idx and mem_org_memories_repo_map_idx.
func (r *OrgNotes) unique(n memory.OrgNote, self string) error {
	for id, o := range r.notes {
		if id == self || o.OrganizationID != n.OrganizationID {
			continue
		}
		if n.Kind == memory.NoteMap && n.Status == memory.NoteActive &&
			o.Kind == memory.NoteMap && o.Status == memory.NoteActive && o.RepositoryID == n.RepositoryID {
			return memory.ErrActiveMapExists
		}
		if n.Status != memory.NoteRejected && o.Status != memory.NoteRejected &&
			o.RepositoryID == n.RepositoryID && o.ContentHash == n.ContentHash {
			return memory.ErrDuplicateNote
		}
	}
	return nil
}

func (r *OrgNotes) Get(_ context.Context, orgID, id string) (*memory.OrgNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	n, ok := r.notes[id]
	if !ok || n.OrganizationID != orgID {
		return nil, nil
	}
	return &n, nil
}

func (r *OrgNotes) GetView(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	n, err := r.Get(ctx, orgID, id)
	if err != nil || n == nil {
		return nil, err
	}
	v := r.view(*n)
	return &v, nil
}

func (r *OrgNotes) view(n memory.OrgNote) memory.OrgNoteView {
	return memory.OrgNoteView{Note: n, ProjectName: r.ProjectNames[n.ProjectID], RepositoryName: r.RepositoryNames[n.RepositoryID]}
}

// InScope is the repository's scope filter (scopeWhere / multiScopeWhere).
func InScope(n memory.OrgNote, orgID string, s memory.OrgScope) bool {
	if n.OrganizationID != orgID || n.Status != memory.NoteActive {
		return false
	}
	if n.RepositoryID != "" {
		if s.RepositoryIDs != nil {
			if !slices.Contains(s.RepositoryIDs, n.RepositoryID) {
				return false
			}
		} else if n.RepositoryID != s.RepositoryID {
			return false
		}
	}
	if n.ProjectID != "" && n.ProjectID != s.ProjectID {
		return false
	}
	return s.Audience == "" || len(n.Audience) == 0 || slices.Contains(n.Audience, s.Audience)
}

// newestFirst returns the notes matching keep, newest first.
func (r *OrgNotes) newestFirst(keep func(memory.OrgNote) bool) []memory.OrgNote {
	var out []memory.OrgNote
	for _, n := range r.notes {
		if keep(n) {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func refs(notes []memory.OrgNote) []memory.NoteRef {
	out := make([]memory.NoteRef, 0, len(notes))
	for _, n := range notes {
		out = append(out, memory.NoteRef{ID: n.ID, Kind: string(n.Kind), Title: n.Title, Tags: n.Tags, RepositoryID: n.RepositoryID})
	}
	return out
}

func (r *OrgNotes) ListIndex(_ context.Context, orgID string, scope memory.OrgScope) ([]memory.NoteRef, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return refs(r.newestFirst(func(n memory.OrgNote) bool { return InScope(n, orgID, scope) })), nil
}

// Search matches every word of text against title+body, case-insensitively.
func (r *OrgNotes) Search(_ context.Context, orgID string, scope memory.OrgScope, text string, tags []string, limit int) ([]memory.NoteRef, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	words := strings.Fields(strings.ToLower(text))
	hits := r.newestFirst(func(n memory.OrgNote) bool {
		if !InScope(n, orgID, scope) {
			return false
		}
		if len(tags) > 0 && !slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(n.Tags, t) }) {
			return false
		}
		hay := strings.ToLower(n.Title + " " + n.Body)
		for _, w := range words {
			if !strings.Contains(hay, w) {
				return false
			}
		}
		return true
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return refs(hits), nil
}

func (r *OrgNotes) Archive(ctx context.Context, orgID, id string) error {
	return r.SetStatus(ctx, orgID, id, []memory.NoteStatus{memory.NoteActive, memory.NoteProposed, memory.NoteRejected}, memory.NoteArchived, "")
}

func (r *OrgNotes) Supersede(ctx context.Context, orgID, oldID, newID string) error {
	if n, _ := r.Get(ctx, orgID, newID); n == nil {
		return memory.ErrNoteNotFound
	}
	if err := r.Archive(ctx, orgID, oldID); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.notes[oldID]
	n.SupersededBy = newID
	r.notes[oldID] = n
	return nil
}

func (r *OrgNotes) ApplyCounters(_ context.Context, orgID string, deltas []memory.CounterDelta) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	for _, d := range deltas {
		n, ok := r.notes[d.NoteID]
		if !ok || n.OrganizationID != orgID {
			continue
		}
		n.Uses += d.Uses
		n.Helpful += d.Helpful
		n.Harmful += d.Harmful
		r.notes[d.NoteID] = n
	}
	return nil
}

func (r *OrgNotes) List(_ context.Context, orgID string, f memory.OrgNoteFilter) ([]memory.OrgNoteView, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	notes := r.newestFirst(func(n memory.OrgNote) bool {
		switch {
		case n.OrganizationID != orgID,
			f.Status != "" && n.Status != f.Status,
			f.Kind != "" && n.Kind != f.Kind,
			f.ProjectID != "" && n.ProjectID != f.ProjectID,
			f.RepositoryID != "" && n.RepositoryID != f.RepositoryID:
			return false
		case f.Before != nil:
			return n.CreatedAt.Before(*f.Before) || (n.CreatedAt.Equal(*f.Before) && n.ID < f.BeforeID)
		}
		return true
	})
	limit := f.Limit
	if limit <= 0 {
		limit = memory.OrgNotesPageMax
	}
	if len(notes) > limit {
		notes = notes[:limit]
	}
	out := make([]memory.OrgNoteView, 0, len(notes))
	for _, n := range notes {
		out = append(out, r.view(n))
	}
	return out, nil
}

func (r *OrgNotes) ListRepositoryContext(_ context.Context, orgID string, scope memory.OrgScope) ([]memory.OrgNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return r.newestFirst(func(n memory.OrgNote) bool {
		if n.RepositoryID == "" || !slices.Contains(scope.RepositoryIDs, n.RepositoryID) || !InScope(n, orgID, scope) {
			return false
		}
		return n.Kind == memory.NoteMap || (n.Kind == memory.NoteFact && n.Origin == memory.OriginRepoDoc)
	}), nil
}

func (r *OrgNotes) CountProposed(_ context.Context, orgID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return 0, r.Err
	}
	count := 0
	for _, n := range r.notes {
		if n.OrganizationID == orgID && n.Kind == memory.NoteDirectiveProposal && n.Status == memory.NoteProposed {
			count++
		}
	}
	return count, nil
}

func (r *OrgNotes) ListActiveAgent(_ context.Context, orgID, projectID, repositoryID string) ([]memory.OrgNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	return r.newestFirst(func(n memory.OrgNote) bool {
		return n.OrganizationID == orgID && n.Status == memory.NoteActive && n.Origin == memory.OriginAgent &&
			n.ProjectID == projectID && n.RepositoryID == repositoryID
	}), nil
}

func (r *OrgNotes) UpdateContent(_ context.Context, orgID, id, title, body, contentHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	n, ok := r.notes[id]
	if !ok || n.OrganizationID != orgID || n.Status != memory.NoteActive ||
		(n.Kind != memory.NoteLesson && n.Kind != memory.NoteFact && n.Kind != memory.NoteMap) {
		return memory.ErrNoteNotFound
	}
	n.Title, n.Body, n.ContentHash = title, body, contentHash
	n.Origin, n.Trust = memory.OriginHuman, memory.TrustFull
	if err := r.unique(n, id); err != nil {
		return err
	}
	n.UpdatedAt = n.UpdatedAt.Add(time.Second)
	r.notes[id] = n
	return nil
}

func (r *OrgNotes) UpdateAgentContent(_ context.Context, orgID, id string, kind memory.NoteKind, title, body, contentHash string, trust int, sources []memory.NoteSource) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	n, ok := r.notes[id]
	if !ok || n.OrganizationID != orgID || n.Status != memory.NoteActive || n.Origin != memory.OriginAgent {
		return memory.ErrNoteNotFound
	}
	n.Kind, n.Title, n.Body, n.ContentHash, n.Trust, n.Sources = kind, title, body, contentHash, trust, sources
	if err := r.unique(n, id); err != nil {
		return err
	}
	n.UpdatedAt = n.UpdatedAt.Add(time.Second)
	r.notes[id] = n
	return nil
}

func (r *OrgNotes) SetStatus(_ context.Context, orgID, id string, from []memory.NoteStatus, to memory.NoteStatus, approvedBy string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	n, ok := r.notes[id]
	if !ok || n.OrganizationID != orgID || !slices.Contains(from, n.Status) {
		return memory.ErrNoteNotFound
	}
	n.Status = to
	if err := r.unique(n, id); err != nil {
		return err
	}
	n.ArchivedAt = nil
	if to == memory.NoteArchived {
		at := epoch.Add(24 * time.Hour)
		n.ArchivedAt = &at
	}
	if approvedBy != "" {
		n.ApprovedBy = approvedBy
	}
	r.notes[id] = n
	return nil
}

func (r *OrgNotes) Delete(_ context.Context, orgID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	n, ok := r.notes[id]
	if !ok || n.OrganizationID != orgID {
		return memory.ErrNoteNotFound
	}
	delete(r.notes, id)
	return nil
}

// UserNotes is an in-memory output.UserMemoryRepository.
type UserNotes struct {
	mu    sync.Mutex
	notes []memory.UserNote
	seq   int
	// Err, when set, is returned by every call.
	Err error
}

func NewUserNotes() *UserNotes {
	return &UserNotes{}
}

func (r *UserNotes) List(_ context.Context, accountID string) ([]memory.UserNote, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	var profile, free []memory.UserNote
	for _, n := range r.notes {
		switch {
		case n.AccountID != accountID:
		case n.Key == "":
			free = append(free, n)
		default:
			profile = append(profile, n)
		}
	}
	return append(profile, free...), nil
}

func (r *UserNotes) next() (string, time.Time) {
	r.seq++
	return ID(r.seq), epoch.Add(time.Duration(r.seq) * time.Minute)
}

func (r *UserNotes) UpsertProfile(_ context.Context, accountID string, key memory.ProfileKey, value string, by memory.UserNoteOrigin) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	n := memory.UserNote{AccountID: accountID, Key: key, Body: value, Origin: by}
	if err := n.Validate(); err != nil {
		return err
	}
	for i, o := range r.notes {
		if o.AccountID == accountID && o.Key == key {
			r.notes[i].Body, r.notes[i].Origin = value, by
			return nil
		}
	}
	n.ID, n.CreatedAt = r.next()
	r.notes = append(r.notes, n)
	return nil
}

func (r *UserNotes) DeleteProfile(_ context.Context, accountID string, key memory.ProfileKey) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	r.notes = slices.DeleteFunc(r.notes, func(n memory.UserNote) bool {
		return n.AccountID == accountID && n.Key == key
	})
	return nil
}

func (r *UserNotes) AddNote(_ context.Context, accountID, body string, by memory.UserNoteOrigin) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return "", r.Err
	}
	n := memory.UserNote{AccountID: accountID, Body: body, Origin: by}
	if err := n.Validate(); err != nil {
		return "", err
	}
	free := 0
	for _, o := range r.notes {
		if o.AccountID == accountID && o.Key == "" {
			free++
		}
	}
	if free >= memory.FreeUserNotesMax {
		return "", memory.ErrLimitReached
	}
	n.ID, n.CreatedAt = r.next()
	r.notes = append(r.notes, n)
	return n.ID, nil
}

func (r *UserNotes) DeleteNote(_ context.Context, accountID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	before := len(r.notes)
	r.notes = slices.DeleteFunc(r.notes, func(n memory.UserNote) bool {
		return n.AccountID == accountID && n.ID == id
	})
	if len(r.notes) == before {
		return memory.ErrNoteNotFound
	}
	return nil
}
