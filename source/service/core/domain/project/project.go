package project

import "errors"

type Project struct {
	ID             string
	Name           string
	Description    string
	OrganizationID string
}

// ErrNotFound is returned when ProjectRepository.GetByID yields no row.
// Handlers should map this to 404; everything else to 500.
var ErrNotFound = errors.New("project not found")

// ErrNameTaken is returned when the organization already has a project with
// that name (names are unique per organization).
var ErrNameTaken = errors.New("a project with this name already exists")
