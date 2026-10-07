package memoryorg

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"naokiagents/service/core/domain/memory"
	domainuuid "naokiagents/service/core/domain/uuid"
)

type patchRequest struct {
	Title *string `json:"title"`
	Body  *string `json:"body"`
}

type approveRequest struct {
	Name    *string `json:"name"`
	Content *string `json:"content"`
}

type proposalDTO struct {
	DirectiveKind string `json:"directiveKind"`
	Why           string `json:"why"`
}

type noteDTO struct {
	ID             string       `json:"id"`
	Kind           string       `json:"kind"`
	Status         string       `json:"status"`
	Title          string       `json:"title"`
	Body           string       `json:"body"`
	Origin         string       `json:"origin"`
	Trust          int          `json:"trust"`
	Tags           []string     `json:"tags"`
	ProjectID      *string      `json:"projectId"`
	ProjectName    *string      `json:"projectName"`
	RepositoryID   *string      `json:"repositoryId"`
	RepositoryName *string      `json:"repositoryName"`
	Uses           int          `json:"uses"`
	Helpful        int          `json:"helpful"`
	Harmful        int          `json:"harmful"`
	LastUsedAt     *time.Time   `json:"lastUsedAt"`
	Anchor         *string      `json:"anchor"`
	Proposal       *proposalDTO `json:"proposal"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	ArchivedAt     *time.Time   `json:"archivedAt"`
}

type listResponse struct {
	Notes      []noteDTO `json:"notes"`
	NextCursor *string   `json:"nextCursor"`
}

type approveResponse struct {
	DirectiveID string  `json:"directiveId"`
	Note        noteDTO `json:"note"`
}

func toNoteDTO(v memory.OrgNoteView) noteDTO {
	n := v.Note
	d := noteDTO{
		ID:             n.ID,
		Kind:           string(n.Kind),
		Status:         string(n.Status),
		Title:          n.Title,
		Body:           n.Body,
		Origin:         string(n.Origin),
		Trust:          n.Trust,
		Tags:           n.Tags,
		ProjectID:      nullable(n.ProjectID),
		ProjectName:    nullable(v.ProjectName),
		RepositoryID:   nullable(n.RepositoryID),
		RepositoryName: nullable(v.RepositoryName),
		Uses:           n.Uses,
		Helpful:        n.Helpful,
		Harmful:        n.Harmful,
		LastUsedAt:     n.LastUsedAt,
		Anchor:         nullable(n.Anchor),
		CreatedAt:      n.CreatedAt,
		UpdatedAt:      n.UpdatedAt,
		ArchivedAt:     n.ArchivedAt,
	}
	if d.Tags == nil {
		d.Tags = []string{}
	}
	if n.Kind == memory.NoteDirectiveProposal {
		p, _ := n.Proposal()
		d.Proposal = &proposalDTO{DirectiveKind: p.DirectiveKind, Why: p.Why}
	}
	return d
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// A cursor is the (created_at, id) of the last note of a page, opaque to the
// client.
func encodeCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(c string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", err
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found || !domainuuid.IsValid(id) {
		return time.Time{}, "", errors.New("malformed cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, "", err
	}
	return t, id, nil
}
