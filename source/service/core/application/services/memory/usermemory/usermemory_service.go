// Package usermemory is how one person wants to be spoken to: the profile
// fields and free notes the person (or the agent, after asking) keeps in
// mem_usr_memories. It is account-scoped and knows no organization.
package usermemory

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/memory/memorytools"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

type Service struct {
	repo output.UserMemoryRepository
}

var _ interfaces.UserMemoryService = (*Service)(nil)

func NewService(repo output.UserMemoryRepository) *Service {
	if repo == nil {
		panic("usermemory: user memory repository is required")
	}
	return &Service{repo: repo}
}

func (s *Service) Get(ctx context.Context, accountID string) (interfaces.UserMemory, error) {
	if strings.TrimSpace(accountID) == "" {
		return interfaces.UserMemory{}, fmt.Errorf("%w: account is required", memory.ErrInvalid)
	}
	notes, err := s.repo.List(ctx, accountID)
	if err != nil {
		return interfaces.UserMemory{}, fmt.Errorf("list user memory: %w", err)
	}
	free := make([]memory.UserNote, 0, len(notes))
	for _, n := range notes {
		if n.Key == "" {
			free = append(free, n)
		}
	}
	return interfaces.UserMemory{Profile: memory.ProfileFromNotes(notes), Notes: free}, nil
}

func (s *Service) PutProfile(ctx context.Context, accountID string, changes map[memory.ProfileKey]*string, by memory.UserNoteOrigin) (interfaces.UserMemory, error) {
	if strings.TrimSpace(accountID) == "" {
		return interfaces.UserMemory{}, fmt.Errorf("%w: account is required", memory.ErrInvalid)
	}
	// Validate everything first so a bad field never leaves the profile half
	// written.
	values := make(map[memory.ProfileKey]string, len(changes))
	for key, value := range changes {
		if !memory.IsProfileKey(key) {
			return interfaces.UserMemory{}, fmt.Errorf("%w: unknown profile key %q", memory.ErrInvalid, key)
		}
		if value == nil {
			continue
		}
		v := normalizeProfileValue(key, *value)
		if memory.Sensitive(v) {
			return interfaces.UserMemory{}, memory.ErrSensitive
		}
		if err := (memory.UserNote{AccountID: accountID, Key: key, Body: v, Origin: by}).Validate(); err != nil {
			return interfaces.UserMemory{}, err
		}
		values[key] = v
	}
	for key, value := range changes {
		if value == nil {
			if err := s.repo.DeleteProfile(ctx, accountID, key); err != nil {
				return interfaces.UserMemory{}, err
			}
			continue
		}
		if err := s.repo.UpsertProfile(ctx, accountID, key, values[key], by); err != nil {
			return interfaces.UserMemory{}, err
		}
	}
	return s.Get(ctx, accountID)
}

// AddNote refuses a note that carries a secret instead of storing it masked:
// a preference with "[REDACTED]" in it is no use to anyone.
func (s *Service) AddNote(ctx context.Context, accountID, body string, by memory.UserNoteOrigin) (memory.UserNote, error) {
	body = strings.TrimSpace(body)
	if clean, found := memory.Scrub(body); found || memory.Sensitive(clean) {
		return memory.UserNote{}, memory.ErrSensitive
	}
	id, err := s.repo.AddNote(ctx, accountID, body, by)
	if err != nil {
		return memory.UserNote{}, err
	}
	// Read it back for the stored created_at.
	notes, err := s.repo.List(ctx, accountID)
	if err != nil {
		return memory.UserNote{}, fmt.Errorf("list user memory: %w", err)
	}
	for _, n := range notes {
		if n.ID == id {
			return n, nil
		}
	}
	return memory.UserNote{}, memory.ErrNoteNotFound
}

func (s *Service) DeleteNote(ctx context.Context, accountID, noteID string) error {
	if !memory.IsID(noteID) {
		return memory.ErrNoteNotFound
	}
	return s.repo.DeleteNote(ctx, accountID, noteID)
}

func (s *Service) Tools(accountID string) []agentloopsvc.Tool {
	if strings.TrimSpace(accountID) == "" {
		return nil
	}
	return []agentloopsvc.Tool{memorytools.NewRemember(s, accountID)}
}

// normalizeProfileValue trims a value and, for an enum key, accepts any case:
// "formal" from an agent means FORMAL. Language codes are lowercase.
func normalizeProfileValue(key memory.ProfileKey, value string) string {
	value = strings.TrimSpace(value)
	if key == memory.KeyLanguage {
		return strings.ToLower(value)
	}
	if len(memory.ProfileValues(key)) > 0 {
		return strings.ToUpper(value)
	}
	return value
}
