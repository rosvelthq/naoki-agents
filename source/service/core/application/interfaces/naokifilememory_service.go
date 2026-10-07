package interfaces

import "context"

// NaokifileMemoryService is what the NAOKIFILE agent does with memory: read it
// into its prompt, search and open notes while it works, and leave one lesson
// behind when the run ends. Everything is bound to the organization and
// repository of the job; a note of another organization is indistinguishable
// from a missing one. Memory is optional for the agent: every error here is
// logged by the caller and the run goes on without it.
type NaokifileMemoryService interface {
	// Section renders the memory block for the system prompt ("" when memory
	// has nothing for this repository). tags are the stack tags of the repo.
	Section(ctx context.Context, scope NaokifileMemoryScope, tags []string) (string, error)
	// Search finds platform notes (any tags when none are given) and the
	// organization's notes for the repository; at most NaokifileSearchLimit hits.
	Search(ctx context.Context, scope NaokifileMemoryScope, query string, tags []string) ([]NaokifileMemoryHit, error)
	// Read opens one note by id; memory.ErrNoteNotFound when it does not exist
	// or is not visible to the scope.
	Read(ctx context.Context, scope NaokifileMemoryScope, id string) (NaokifileMemoryNote, error)
	// RecordLesson stores a lesson for the repository, replacing the live note
	// with the same title. It writes nothing when the repository is not linked
	// to the organization or the text still looks sensitive after scrubbing.
	RecordLesson(ctx context.Context, req NaokifileLessonRequest) (NaokifileLessonResult, error)
}

// NaokifileSearchLimit caps the hits of one search.
const NaokifileSearchLimit = 8

// NaokifileMemoryScope says whose job is asking. Both fields are required.
type NaokifileMemoryScope struct {
	OrganizationID string
	RepositoryID   string
}

// Scopes of a hit or a note.
const (
	NaokifileScopePlatform = "platform"
	NaokifileScopeRepo     = "repo"
)

type NaokifileMemoryHit struct {
	ID    string
	Scope string // NaokifileScopePlatform | NaokifileScopeRepo
	Title string
}

type NaokifileMemoryNote struct {
	ID    string
	Scope string
	Title string
	Body  string
	Tags  []string
}

// NaokifileLessonRequest is a finished lesson. Body is scrubbed by the service;
// KnownSecrets are values that must never reach a note.
type NaokifileLessonRequest struct {
	Scope        NaokifileMemoryScope
	JobID        string
	Title        string
	Body         string
	Anchor       string
	Tags         []string
	KnownSecrets []string
	// Replaces names other titles the new note retires in this repository,
	// besides its own (a success retires "what did not work").
	Replaces []string
}

type NaokifileLessonResult struct {
	Written bool
	NoteID  string
	// Reason says why nothing was written ("" when Written).
	Reason string
}
