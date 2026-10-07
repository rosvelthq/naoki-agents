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
	// PromptNoteIDs returns the organization note ids whose bodies Section puts
	// in the prompt (currently the repository map and repo-doc summary).
	PromptNoteIDs(ctx context.Context, scope NaokifileMemoryScope) ([]string, error)
	// Search finds platform notes (any tags when none are given) and the
	// organization's notes for the repository; at most NaokifileSearchLimit hits.
	Search(ctx context.Context, scope NaokifileMemoryScope, query string, tags []string) ([]NaokifileMemoryHit, error)
	// Read opens one note by id; memory.ErrNoteNotFound when it does not exist
	// or is not visible to the scope.
	Read(ctx context.Context, scope NaokifileMemoryScope, id string) (NaokifileMemoryNote, error)
	// RecordUse applies one run's in-memory usage set after the loop ends.
	// It never runs while a note is being read.
	RecordUse(ctx context.Context, scope NaokifileMemoryScope, ids []string, outcome NaokifileRunOutcome) error
	// WantMap reports whether the repository needs a fresh map at head.
	WantMap(ctx context.Context, scope NaokifileMemoryScope, head string) (bool, error)
	// RecordLesson stores a lesson for the repository, replacing the live note
	// with the same title. It writes nothing when the repository is not linked
	// to the organization or the text still looks sensitive after scrubbing.
	RecordLesson(ctx context.Context, req NaokifileLessonRequest) (NaokifileLessonResult, error)
	// RecordRepositoryMap stores a map and, when supplied, a summary of the
	// repository's own agent documentation.
	RecordRepositoryMap(ctx context.Context, req NaokifileRepositoryMapRequest) (NaokifileRepositoryMapResult, error)
	// WantProfile reports whether the repository needs its profile written at
	// head: it has none, or the newest is older than the profile age and was
	// written at another commit. An empty head answers from age alone, so a
	// caller can skip a sandbox before it knows the head and ask again after.
	WantProfile(ctx context.Context, scope NaokifileMemoryScope, head string) (bool, error)
	// RecordRepositoryProfile stores the overview as the repository map and one
	// FACT per known section title, each replacing the live note with the same
	// title. Same gates as a lesson; one section's refusal does not stop the rest.
	RecordRepositoryProfile(ctx context.Context, req NaokifileRepositoryProfileRequest) (NaokifileRepositoryProfileResult, error)
}

// NaokifileRepositoryProfileRequest is a finished profile. Sections carry the
// exact titles of the profile catalogue; an unknown title is not written.
type NaokifileRepositoryProfileRequest struct {
	Scope        NaokifileMemoryScope
	JobID        string
	Overview     string
	Sections     []NaokifileProfileSection
	Anchor       string
	Tags         []string
	KnownSecrets []string
}

type NaokifileProfileSection struct {
	Title string
	Body  string
}

type NaokifileRepositoryProfileResult struct {
	Map      NaokifileLessonResult
	Sections []NaokifileProfileSectionResult
}

type NaokifileProfileSectionResult struct {
	Title  string
	Result NaokifileLessonResult
}

type NaokifileRepositoryMapRequest struct {
	Scope           NaokifileMemoryScope
	JobID           string
	Map             string
	RepoDocsSummary string
	Anchor          string
	Tags            []string
	KnownSecrets    []string
}

type NaokifileRepositoryMapResult struct {
	Map     NaokifileLessonResult
	RepoDoc NaokifileLessonResult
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

// NaokifileRunOutcome is how a run ended, for the notes it used: a success
// counts as helpful, a failure as harmful, and an interrupted run (provider or
// infrastructure error) only as a use, since the notes did not cause it.
type NaokifileRunOutcome int

const (
	NaokifileRunInterrupted NaokifileRunOutcome = iota
	NaokifileRunSucceeded
	NaokifileRunFailed
)
