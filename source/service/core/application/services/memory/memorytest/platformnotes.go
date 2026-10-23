package memorytest

import (
	"context"
	"slices"
	"strings"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

// PlatformNotes is a read-only in-memory platform catalogue.
type PlatformNotes struct {
	Notes []memory.PlatformNote
	Err   error
}

var _ output.PlatformNoteReader = (*PlatformNotes)(nil)

func (r *PlatformNotes) ListIndex(_ context.Context, audience string, tags []string) ([]memory.NoteRef, error) {
	notes := slices.Clone(r.Notes)
	slices.SortFunc(notes, func(a, b memory.PlatformNote) int { return strings.Compare(a.SourceKey, b.SourceKey) })
	var refs []memory.NoteRef
	for _, n := range notes {
		if n.Status == memory.PlatformActive && (audience == "" || slices.Contains(n.Audience, audience)) && platformTags(n, tags) {
			refs = append(refs, platformRef(n))
		}
	}
	return refs, r.Err
}

func (r *PlatformNotes) Get(_ context.Context, id string) (*memory.PlatformNote, error) {
	for _, n := range r.Notes {
		if n.ID == id && n.Status == memory.PlatformActive {
			return &n, r.Err
		}
	}
	return nil, r.Err
}

func (r *PlatformNotes) Search(_ context.Context, query string, tags []string, limit int) ([]memory.NoteRef, error) {
	var refs []memory.NoteRef
	for _, n := range r.Notes {
		if n.Status == memory.PlatformActive && platformTags(n, tags) && strings.Contains(strings.ToLower(n.Title+" "+n.Body), strings.ToLower(query)) {
			refs = append(refs, platformRef(n))
			if len(refs) == limit {
				break
			}
		}
	}
	return refs, r.Err
}

func platformTags(n memory.PlatformNote, tags []string) bool {
	return len(tags) == 0 || slices.ContainsFunc(tags, func(tag string) bool { return slices.Contains(n.Tags, tag) })
}

func platformRef(n memory.PlatformNote) memory.NoteRef {
	return memory.NoteRef{ID: n.ID, Kind: string(n.Kind), Title: n.Title, Tags: n.Tags}
}
