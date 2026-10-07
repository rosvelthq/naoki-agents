// Package orgmemory is how the people of an organization review and curate
// what Naoki learned about it: list, edit, archive/restore and delete notes,
// and approve or reject the directives agents propose. Every operation is
// bound to one org; a note of another org is memory.ErrNoteNotFound.
package orgmemory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

// DirectiveDraft is the org directive an approved proposal becomes.
type DirectiveDraft struct {
	OrganizationID string
	Name           string
	Description    string
	Content        string
	Kind           organization.DirectiveKind
	Rel            organization.DirectiveRel
}

// DirectiveCreator creates an org directive through the directives create use
// case (validation and storage stay there) and returns its id. It runs on the
// ctx it is given, which carries the approval's transaction.
type DirectiveCreator func(ctx context.Context, draft DirectiveDraft) (string, error)

type Service struct {
	repo            output.OrgNoteManagementRepository
	createDirective DirectiveCreator
	tx              output.TxManager
}

var _ interfaces.OrgMemoryService = (*Service)(nil)

func NewService(repo output.OrgNoteManagementRepository, createDirective DirectiveCreator, tx output.TxManager) *Service {
	if repo == nil || createDirective == nil || tx == nil {
		panic("orgmemory: repository, directive creator and transaction manager are required")
	}
	return &Service{repo: repo, createDirective: createDirective, tx: tx}
}

func (s *Service) List(ctx context.Context, orgID string, f memory.OrgNoteFilter) ([]memory.OrgNoteView, error) {
	if f.Status == "" {
		f.Status = memory.NoteActive
	}
	return s.repo.List(ctx, orgID, f)
}

func (s *Service) Patch(ctx context.Context, orgID, id string, edit interfaces.NoteEdit) (*memory.OrgNoteView, error) {
	if edit.Title == nil && edit.Body == nil {
		return nil, fmt.Errorf("%w: title or body is required", memory.ErrInvalid)
	}
	n, err := s.get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	switch {
	case n.Status != memory.NoteActive:
		return nil, memory.ErrConflict
	case n.Kind != memory.NoteLesson && n.Kind != memory.NoteFact && n.Kind != memory.NoteMap:
		return nil, memory.ErrConflict
	}
	if edit.Title != nil {
		n.Title = *edit.Title
	}
	if edit.Body != nil {
		n.Body = *edit.Body
	}
	if n.Title, err = scrubbed(n.Title); err != nil {
		return nil, err
	}
	if n.Body, err = scrubbed(n.Body); err != nil {
		return nil, err
	}
	n.Origin = memory.OriginHuman
	n.Trust = memory.TrustFull
	n.ContentHash = memory.ContentHash(n.Title, n.Body)
	if err := n.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateContent(ctx, orgID, id, n.Title, n.Body, n.ContentHash); err != nil {
		return nil, err
	}
	return s.view(ctx, orgID, id)
}

// Archive takes an ACTIVE note out of the agents' context, or sets a pending
// proposal aside without rejecting it.
func (s *Service) Archive(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	n, err := s.get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if n.Status != memory.NoteActive && n.Status != memory.NoteProposed {
		return nil, memory.ErrConflict
	}
	if err := s.repo.SetStatus(ctx, orgID, id, []memory.NoteStatus{n.Status}, memory.NoteArchived, ""); err != nil {
		return nil, err
	}
	return s.view(ctx, orgID, id)
}

// Restore brings an archived note back: a note to ACTIVE, a proposal back to
// PROPOSED. A proposal that was approved stays archived, since its directive
// already exists.
func (s *Service) Restore(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	n, err := s.get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if n.Status != memory.NoteArchived {
		return nil, memory.ErrConflict
	}
	to := memory.NoteActive
	if n.Kind == memory.NoteDirectiveProposal {
		if n.ApprovedBy != "" {
			return nil, memory.ErrConflict
		}
		to = memory.NoteProposed
	}
	if err := s.repo.SetStatus(ctx, orgID, id, []memory.NoteStatus{memory.NoteArchived}, to, ""); err != nil {
		return nil, err
	}
	return s.view(ctx, orgID, id)
}

func (s *Service) Delete(ctx context.Context, orgID, id string) error {
	if !memory.IsID(id) {
		return memory.ErrNoteNotFound
	}
	return s.repo.Delete(ctx, orgID, id)
}

func (s *Service) Reject(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	n, err := s.get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if n.Kind != memory.NoteDirectiveProposal || n.Status != memory.NoteProposed {
		return nil, memory.ErrConflict
	}
	if err := s.repo.SetStatus(ctx, orgID, id, []memory.NoteStatus{memory.NoteProposed}, memory.NoteRejected, ""); err != nil {
		return nil, err
	}
	return s.view(ctx, orgID, id)
}

// Approve creates the directive and archives the proposal as approved in one
// transaction: either both happen or neither does. A directive name that is
// already taken fails the whole approval (organization.ErrCatalogNameTaken).
func (s *Service) Approve(ctx context.Context, orgID, accountID, id string, edit interfaces.ProposalEdit) (string, *memory.OrgNoteView, error) {
	n, err := s.get(ctx, orgID, id)
	if err != nil {
		return "", nil, err
	}
	if n.Status != memory.NoteProposed {
		return "", nil, memory.ErrConflict
	}
	proposal, ok := n.Proposal()
	if !ok {
		return "", nil, fmt.Errorf("%w: the proposal has no directive kind", memory.ErrInvalid)
	}
	name, content := n.Title, n.Body
	if edit.Name != nil {
		name = *edit.Name
	}
	if edit.Content != nil {
		content = *edit.Content
	}
	if name, err = scrubbed(name); err != nil {
		return "", nil, err
	}
	if content, err = scrubbed(content); err != nil {
		return "", nil, err
	}
	draft := DirectiveDraft{
		OrganizationID: orgID,
		Name:           name,
		Description:    proposal.Why,
		Content:        content,
		Kind:           organization.DirectiveKind(proposal.DirectiveKind),
	}
	if n.ProjectID != "" {
		draft.Rel.Projects = []string{n.ProjectID}
	}

	txCtx, tx, err := s.tx.Begin(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("begin approval: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	directiveID, err := s.createDirective(txCtx, draft)
	if err != nil {
		return "", nil, err
	}
	if err := s.repo.SetStatus(txCtx, orgID, id, []memory.NoteStatus{memory.NoteProposed}, memory.NoteArchived, accountID); err != nil {
		if errors.Is(err, memory.ErrNoteNotFound) {
			// Approved or rejected by someone else since the read above.
			return "", nil, memory.ErrConflict
		}
		return "", nil, err
	}
	if err := tx.Commit(); err != nil {
		return "", nil, fmt.Errorf("commit approval: %w", err)
	}
	view, err := s.view(ctx, orgID, id)
	if err != nil {
		return "", nil, err
	}
	return directiveID, view, nil
}

func (s *Service) get(ctx context.Context, orgID, id string) (*memory.OrgNote, error) {
	if !memory.IsID(id) {
		return nil, memory.ErrNoteNotFound
	}
	n, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, memory.ErrNoteNotFound
	}
	return n, nil
}

func (s *Service) view(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	v, err := s.repo.GetView(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, memory.ErrNoteNotFound
	}
	return v, nil
}

// scrubbed masks secrets in text and refuses it when one survives the mask.
func scrubbed(text string) (string, error) {
	clean, _ := memory.Scrub(strings.TrimSpace(text))
	if memory.Sensitive(clean) {
		return "", memory.ErrSensitive
	}
	return clean, nil
}
