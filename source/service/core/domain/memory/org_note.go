package memory

import (
	"strings"
	"time"
)

type NoteKind string

const (
	NoteLesson            NoteKind = "LESSON"
	NoteFact              NoteKind = "FACT"
	NoteDirectiveProposal NoteKind = "DIRECTIVE_PROPOSAL"
	// NoteMap describes one repository: where things live, entry points, how to
	// run and test, conventions. At most one is active per repository.
	NoteMap NoteKind = "MAP"
)

type NoteStatus string

const (
	NoteActive   NoteStatus = "ACTIVE"
	NoteProposed NoteStatus = "PROPOSED"
	NoteArchived NoteStatus = "ARCHIVED"
	NoteRejected NoteStatus = "REJECTED"
)

type NoteOrigin string

const (
	OriginAgent  NoteOrigin = "AGENT"
	OriginHuman  NoteOrigin = "HUMAN"
	OriginSystem NoteOrigin = "SYSTEM"
	// OriginRepoDoc is content summarized from the repository's own AGENTS.md /
	// CLAUDE.md: written by the customer's repo, not by us, so trusted less.
	OriginRepoDoc NoteOrigin = "REPO_DOC"
)

// OrgNote is something an organization learned. It always belongs to an
// organization; ProjectID and RepositoryID narrow it.
type OrgNote struct {
	ID             string
	OrganizationID string
	ProjectID      string
	RepositoryID   string
	Kind           NoteKind
	Status         NoteStatus
	Audience       []string
	Tags           []string
	Title          string
	Body           string
	Origin         NoteOrigin
	ContentHash    string
	// Trust is 0..100; 0 means unset and the repository stores DefaultTrust(Origin).
	Trust int
	// Anchor is the NAOKIFILE sha or commit the note was true for.
	Anchor       string
	Uses         int
	Helpful      int
	Harmful      int
	LastUsedAt   *time.Time
	CreatedBy    string
	CreatedByJob string
	ApprovedBy   string
	SupersededBy string
	ArchivedAt   *time.Time
	Sources      []NoteSource
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// SourcesMax caps the sources one note carries (stored as jsonb on the note).
const SourcesMax = 10

// NoteSource says where a note came from.
type NoteSource struct {
	Kind    SourceKind `json:"kind"`
	RefID   string     `json:"ref_id"`
	Excerpt string     `json:"excerpt,omitempty"`
}

type SourceKind string

const (
	SourceJob        SourceKind = "JOB"
	SourceTicket     SourceKind = "TICKET"
	SourceThread     SourceKind = "THREAD"
	SourceMessage    SourceKind = "MESSAGE"
	SourceImageBuild SourceKind = "IMAGE_BUILD"
)

// Validate checks a note before it is written. A DIRECTIVE_PROPOSAL never
// enters as ACTIVE memory and its body is the rationale.
func (n OrgNote) Validate() error {
	if strings.TrimSpace(n.OrganizationID) == "" {
		return invalid("organization is required")
	}
	switch n.Kind {
	case NoteLesson, NoteFact, NoteDirectiveProposal, NoteMap:
	default:
		return invalid("unknown note kind %q", n.Kind)
	}
	switch n.Status {
	case NoteActive, NoteProposed, NoteArchived, NoteRejected:
	default:
		return invalid("unknown note status %q", n.Status)
	}
	if n.Kind == NoteDirectiveProposal && n.Status == NoteActive {
		return invalid("a directive proposal cannot be active")
	}
	if n.Kind == NoteMap && strings.TrimSpace(n.RepositoryID) == "" {
		return invalid("a map needs a repository")
	}
	if n.Trust < 0 || n.Trust > 100 {
		return invalid("trust must be 0..100")
	}
	if n.Kind != NoteDirectiveProposal && n.Status == NoteProposed {
		return invalid("only a directive proposal can be proposed")
	}
	switch n.Origin {
	case OriginAgent, OriginHuman, OriginSystem, OriginRepoDoc:
	default:
		return invalid("unknown note origin %q", n.Origin)
	}
	if err := checkRange("title", n.Title, TitleMin, TitleMax); err != nil {
		return err
	}
	if err := checkRange("body", n.Body, 1, BodyMax); err != nil {
		return err
	}
	if err := checkTags("audience", n.Audience); err != nil {
		return err
	}
	if err := checkTags("tags", n.Tags); err != nil {
		return err
	}
	if len(n.Sources) > SourcesMax {
		return invalid("more than %d sources", SourcesMax)
	}
	for _, s := range n.Sources {
		switch s.Kind {
		case SourceJob, SourceTicket, SourceThread, SourceMessage, SourceImageBuild:
		default:
			return invalid("unknown source kind %q", s.Kind)
		}
		if strings.TrimSpace(s.RefID) == "" {
			return invalid("source reference is required")
		}
		if err := checkRange("source excerpt", s.Excerpt, 0, SourceExcerptMax); err != nil {
			return err
		}
	}
	return nil
}

// CounterDelta is one note's usage since the last batch.
type CounterDelta struct {
	NoteID  string
	Uses    int
	Helpful int
	Harmful int
	UsedAt  time.Time
}

// NoteRef is the short form shown in an index: enough to decide what to open.
type NoteRef struct {
	ID    string
	Kind  string
	Title string
	Tags  []string
	// RepositoryID is the repository an org note is about; "" for org- or
	// project-wide notes and for platform notes.
	RepositoryID string
}

// OrgScope narrows an org's notes to what applies to one project/repository:
// org-wide notes always, plus the project's and the repository's own.
type OrgScope struct {
	ProjectID    string
	RepositoryID string
	// RepositoryIDs, when non-nil, replaces RepositoryID with a set: a session
	// works on every repository linked to its project. An empty non-nil set
	// matches no repository-scoped note.
	RepositoryIDs []string
	Audience      string
}

// OrgNotesPageMax is the page size of the org memory listing.
const OrgNotesPageMax = 50

// OrgNoteFilter selects one page of an organization's notes for the people
// who manage them, newest first. Empty fields do not filter; Before/BeforeID
// is the keyset of the last note of the previous page.
type OrgNoteFilter struct {
	Status       NoteStatus
	Kind         NoteKind
	ProjectID    string
	RepositoryID string
	Before       *time.Time
	BeforeID     string
	Limit        int
}

// OrgNoteView is a note with the names a person needs to read it.
type OrgNoteView struct {
	Note           OrgNote
	ProjectName    string
	RepositoryName string
}

// ProposalTagPrefix marks the directive kind a DIRECTIVE_PROPOSAL asks for:
// its tags carry "directive:<kind lowercased>".
const ProposalTagPrefix = "directive:"

// ProposalKinds are the directive kinds an agent may propose.
var ProposalKinds = []string{"CONVENTION", "RULE", "WORKFLOW", "GUIDE"}

// ProposalsPendingMax caps the proposals waiting for review in one org.
const ProposalsPendingMax = 3

// DirectiveProposal is what a DIRECTIVE_PROPOSAL note asks an admin to create.
// The note stores it without columns of its own: the kind in a tag, the
// rationale as the excerpt of its THREAD source, name and content as title
// and body.
type DirectiveProposal struct {
	DirectiveKind string
	Why           string
}

// Proposal derives the proposal a DIRECTIVE_PROPOSAL note carries. ok is
// false for any other kind of note, or one whose kind tag is missing.
func (n OrgNote) Proposal() (DirectiveProposal, bool) {
	if n.Kind != NoteDirectiveProposal {
		return DirectiveProposal{}, false
	}
	var p DirectiveProposal
	for _, t := range n.Tags {
		if kind, found := strings.CutPrefix(t, ProposalTagPrefix); found {
			p.DirectiveKind = strings.ToUpper(kind)
			break
		}
	}
	for _, s := range n.Sources {
		if s.Kind == SourceThread {
			p.Why = s.Excerpt
			break
		}
	}
	for _, k := range ProposalKinds {
		if p.DirectiveKind == k {
			return p, true
		}
	}
	return p, false
}

const (
	TrustFull    = 100
	TrustRepoDoc = 50
	// TrustSessionAgent is below repository-indexing notes until repeated use
	// establishes that a session lesson remains useful.
	TrustSessionAgent = 25
)

// DefaultTrust is the trust a note of this origin starts with.
func DefaultTrust(origin NoteOrigin) int {
	if origin == OriginRepoDoc {
		return TrustRepoDoc
	}
	return TrustFull
}
