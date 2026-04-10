package addcomment

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type AddComment struct {
	commentRepo output.IssueCommentRepository
	issueRepo   output.InternalIssueRepository
	logger      output.Logger
	eventStore  output.IssueEventStore // optional
}

func NewAddComment(commentRepo output.IssueCommentRepository, issueRepo output.InternalIssueRepository, logger output.Logger) *AddComment {
	return &AddComment{
		commentRepo: commentRepo,
		issueRepo:   issueRepo,
		logger:      logger,
	}
}

func (uc *AddComment) SetEventStore(es output.IssueEventStore) { uc.eventStore = es }

func (uc *AddComment) Execute(ctx context.Context, cmd Command) (issue.Comment, error) {
	if cmd.Body == "" {
		return issue.Comment{}, fmt.Errorf("body is required")
	}
	if cmd.IssueID == "" {
		return issue.Comment{}, fmt.Errorf("issue_id is required")
	}

	role, err := issue.ParseCommentRole(cmd.Role)
	if err != nil {
		return issue.Comment{}, err
	}
	kind, err := issue.ParseCommentKind(cmd.Kind)
	if err != nil {
		return issue.Comment{}, err
	}

	// Verify the issue exists.
	iss, err := uc.issueRepo.Get(ctx, cmd.IssueID)
	if err != nil {
		return issue.Comment{}, fmt.Errorf("issue not found: %w", err)
	}

	// Verify parent exists when replying.
	if cmd.ParentID != "" {
		if _, err := uc.commentRepo.Get(ctx, cmd.ParentID); err != nil {
			return issue.Comment{}, fmt.Errorf("parent comment not found: %w", err)
		}
	}

	id, err := generateID()
	if err != nil {
		return issue.Comment{}, err
	}

	now := time.Now().UTC()
	c := issue.Comment{
		ID:        id,
		IssueID:   cmd.IssueID,
		ParentID:  cmd.ParentID,
		Author:    cmd.Author,
		Role:      role,
		Kind:      kind,
		Body:      cmd.Body,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := uc.commentRepo.Create(ctx, c); err != nil {
		return issue.Comment{}, fmt.Errorf("persist comment: %w", err)
	}

	uc.logger.Info("comment added",
		ports.F("comment_id", id),
		ports.F("issue_id", cmd.IssueID),
		ports.F("kind", cmd.Kind),
		ports.F("role", cmd.Role),
	)

	if uc.eventStore != nil {
		evtID, _ := generateID()
		payload, _ := json.Marshal(map[string]string{
			"kind":      string(kind),
			"role":      string(role),
			"parent_id": cmd.ParentID,
			"author":    cmd.Author,
		})
		_ = uc.eventStore.Store(ctx, output.IssueEvent{
			ID:        evtID,
			IssueID:   iss.ID,
			ProjectID: iss.ProjectID,
			EventType: "comment_added",
			Payload:   string(payload),
			CreatedAt: now,
		})
	}

	return c, nil
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate ID: %w", err)
	}
	return fmt.Sprintf("%x", b), nil
}
