// Package versionmarks manages the labels and favorites attached to completed
// session turns. Marks belong to turn IDs, so they survive conversation forks.
package versionmarks

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"naokiagents/services/conversations"
)

const MaxNameRunes = 80

var ErrNameTooLong = errors.New("name must be at most 80 characters")

// Turns is the validation restore already uses to decide whether a turn is a
// finished member of a thread's lineage.
type Turns interface {
	ValidateFinishedTurn(ctx context.Context, organizationID, threadID, turnID string) error
}

// Marks is the narrow conversations-store surface this use case needs.
type Marks interface {
	ListVersionMarks(ctx context.Context, q conversations.ListVersionMarks) ([]conversations.VersionMark, error)
	SetVersionMark(ctx context.Context, cmd conversations.SetVersionMark) (*conversations.VersionMark, error)
}

type UseCase struct {
	turns Turns
	marks Marks
}

func NewUseCase(turns Turns, marks Marks) *UseCase {
	if turns == nil || marks == nil {
		panic("version marks: required dependency is nil")
	}
	return &UseCase{turns: turns, marks: marks}
}

type ListCommand struct {
	OrganizationID string
	ThreadID       string
}

func (u *UseCase) List(ctx context.Context, cmd ListCommand) ([]conversations.VersionMark, error) {
	return u.marks.ListVersionMarks(ctx, conversations.ListVersionMarks{
		OrganizationID: cmd.OrganizationID,
		ThreadID:       cmd.ThreadID,
	})
}

type SetCommand struct {
	OrganizationID string
	ThreadID       string
	TicketID       string
	TurnID         string
	Name           *string
	Favorite       bool
	UpdatedBy      string
}

// Set fully replaces a turn mark. A nil result means the unmarked state was
// stored by deleting the row.
func (u *UseCase) Set(ctx context.Context, cmd SetCommand) (*conversations.VersionMark, error) {
	name := normalizeName(cmd.Name)
	if name != nil && utf8.RuneCountInString(*name) > MaxNameRunes {
		return nil, ErrNameTooLong
	}
	if err := u.turns.ValidateFinishedTurn(ctx, cmd.OrganizationID, cmd.ThreadID, cmd.TurnID); err != nil {
		return nil, err
	}
	return u.marks.SetVersionMark(ctx, conversations.SetVersionMark{
		OrganizationID: cmd.OrganizationID,
		TurnID:         cmd.TurnID,
		TicketID:       cmd.TicketID,
		Name:           name,
		Favorite:       cmd.Favorite,
		UpdatedBy:      cmd.UpdatedBy,
	})
}

func normalizeName(name *string) *string {
	if name == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*name)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
