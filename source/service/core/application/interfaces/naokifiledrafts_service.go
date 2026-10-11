package interfaces

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileScope identifies the project-scoped NAOKIFILE document.
type NaokifileScope struct {
	OrganizationID string
	ProjectID      string
	RepositoryID   string
}

// NaokifileDraftsService manages immutable draft revisions and their mutable head.
type NaokifileDraftsService interface {
	GetSnapshot(ctx context.Context, request NaokifileGetSnapshotRequest) (NaokifileSnapshot, error)
	Save(ctx context.Context, request NaokifileSaveDraftRequest) (NaokifileSnapshot, error)
	AcceptProposal(ctx context.Context, request NaokifileProposalDecisionRequest) (NaokifileSnapshot, error)
	RejectProposal(ctx context.Context, request NaokifileProposalDecisionRequest) (naokifile.Revision, error)
	Discard(ctx context.Context, request NaokifileDiscardDraftRequest) (NaokifileSnapshot, error)
	SyncRepoBlob(ctx context.Context, request NaokifileSyncRepoBlobRequest) (NaokifileSnapshot, error)
	// Propose creates an AI/ticket proposal revision without moving the shared head.
	Propose(ctx context.Context, request NaokifileProposeRequest) (naokifile.Revision, error)
}

type NaokifileProposeRequest struct {
	Scope            NaokifileScope
	Content          []byte
	BaseBranch       string
	BaseCommitSHA    string
	AuthorKind       naokifile.AuthorKind
	AuthorID         string
	IdempotencyKey   string
	ParentRevisionID string
	SourceKind       naokifile.SourceKind // AI_PROPOSAL or TICKET_PROPOSAL
}

type NaokifileGetSnapshotRequest struct{ Scope NaokifileScope }

type NaokifileSaveDraftRequest struct {
	Scope               NaokifileScope
	Content             []byte
	ExpectedHeadVersion int64
	BaseBranch          string
	BaseCommitSHA       string
	AuthorKind          naokifile.AuthorKind
	AuthorID            string
	IdempotencyKey      string
}

type NaokifileProposalDecisionRequest struct {
	Scope               NaokifileScope
	RevisionID          string
	ExpectedHeadVersion int64
	AccountID           string
}

type NaokifileDiscardDraftRequest struct {
	Scope               NaokifileScope
	ExpectedHeadVersion int64
}

type NaokifileSyncRepoBlobRequest struct {
	Scope               NaokifileScope
	Content             []byte
	Branch              string
	CommitSHA           string
	ExpectedHeadVersion int64
}

// NaokifileSnapshot is the current head and its immutable revision when present.
type NaokifileSnapshot struct {
	Head       *naokifile.Head
	Revision   *naokifile.Revision
	Repository *NaokifileRepositoryContext
	// Blob* carry the committed NAOKIFILE: the effective REPO_BLOB view when
	// there is no draft head, the Diff baseline when there is one.
	BlobFound       bool
	BlobContent     []byte
	BlobBranch      string
	BlobCommitSHA   string
	BlobContentHash string
	// Promotable answers "would Publish succeed right now?", evaluated with the
	// same rule promote enforces. PromotionBlockedReason explains a false.
	Promotable             bool
	PromotionBlockedReason string
	// Operations and Scripts describe what the parsed head declares, so the Lab
	// offers real actions instead of a fixed list of all four.
	Operations []string
	Scripts    []string
	// RunnableOperations is the subset the pipeline can actually execute today.
	// The difference between the two is what the document promises and the
	// engine cannot yet deliver.
	RunnableOperations []string
}

// NaokifileRepositoryContext is the linked VCS identity shown in Lab UI.
type NaokifileRepositoryContext struct {
	FullName      string
	Provider      string
	Branch        string
	HeadCommitSHA string
}
