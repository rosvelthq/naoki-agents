package naokifile

import (
	"errors"
	"time"
)

// SourceKind identifies where a revision's authored bytes came from.
type SourceKind string

const (
	SourceKindDraft          SourceKind = "DRAFT"
	SourceKindAIProposal     SourceKind = "AI_PROPOSAL"
	SourceKindTicketProposal SourceKind = "TICKET_PROPOSAL"
	SourceKindRepoBlob       SourceKind = "REPO_BLOB"
)

var validSourceKinds = map[SourceKind]bool{
	SourceKindDraft:          true,
	SourceKindAIProposal:     true,
	SourceKindTicketProposal: true,
	SourceKindRepoBlob:       true,
}

func (k SourceKind) IsValid() bool { return validSourceKinds[k] }
func (k SourceKind) String() string { return string(k) }

// AuthorKind identifies who authored a revision.
type AuthorKind string

const (
	AuthorKindAccount AuthorKind = "ACCOUNT"
	AuthorKindAgent   AuthorKind = "AGENT"
	AuthorKindTicket  AuthorKind = "TICKET"
	AuthorKindSystem  AuthorKind = "SYSTEM"
)

var validAuthorKinds = map[AuthorKind]bool{
	AuthorKindAccount: true,
	AuthorKindAgent:   true,
	AuthorKindTicket:  true,
	AuthorKindSystem:  true,
}

func (k AuthorKind) IsValid() bool { return validAuthorKinds[k] }
func (k AuthorKind) String() string { return string(k) }

// ProposalState is the decision lifecycle for proposal revisions.
type ProposalState string

const (
	ProposalStateNone     ProposalState = "NONE"
	ProposalStateProposed ProposalState = "PROPOSED"
	ProposalStateAccepted ProposalState = "ACCEPTED"
	ProposalStateRejected ProposalState = "REJECTED"
)

var validProposalStates = map[ProposalState]bool{
	ProposalStateNone:     true,
	ProposalStateProposed: true,
	ProposalStateAccepted: true,
	ProposalStateRejected: true,
}

var proposalTransitions = map[ProposalState][]ProposalState{
	ProposalStateProposed: {ProposalStateAccepted, ProposalStateRejected},
}

func (s ProposalState) IsValid() bool { return validProposalStates[s] }
func (s ProposalState) String() string { return string(s) }

func (s ProposalState) IsTerminal() bool {
	return s == ProposalStateAccepted || s == ProposalStateRejected
}

func (s ProposalState) CanTransitionTo(next ProposalState) bool {
	for _, allowed := range proposalTransitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// ErrInvalidProposalTransition is returned when a proposal decision is illegal.
var ErrInvalidProposalTransition = errors.New("invalid naokifile proposal transition")

// DecideProposal applies PROPOSED → ACCEPTED|REJECTED.
func (r *Revision) DecideProposal(next ProposalState, decidedByAccountID string, at time.Time) error {
	if r == nil {
		return errors.New("revision is nil")
	}
	if !r.ProposalState.CanTransitionTo(next) {
		return ErrInvalidProposalTransition
	}
	r.ProposalState = next
	r.DecidedByAccountID = decidedByAccountID
	r.DecidedAt = &at
	return nil
}

// Revision is an immutable NAOKIFILE content snapshot.
// Content, hashes, source, base, and author must not change after create.
type Revision struct {
	ID                 string
	OrganizationID     string
	ProjectID          string
	RepositoryID       string
	SourceKind         SourceKind
	AuthoredContent    []byte
	NormalizedContent  []byte
	DocumentHash       string
	ImageFingerprint   string
	ParentRevisionID   string
	BaseBranch         string
	BaseCommitSHA      string
	AuthorKind         AuthorKind
	AuthorID           string
	IdempotencyKey     string
	ProposalState      ProposalState
	DecidedByAccountID string
	CreatedAt          time.Time
	DecidedAt          *time.Time
}

// Head is the mutable pointer to the current revision for a project+repo scope.
type Head struct {
	OrganizationID string
	ProjectID      string
	RepositoryID   string
	HeadRevisionID string
	SourceKind     SourceKind
	Version        int64
	SupersededAt   *time.Time
	UpdatedAt      time.Time
}

// ErrRevisionConflict is returned when CAS on head version fails.
var ErrRevisionConflict = errors.New("naokifile revision conflict")
