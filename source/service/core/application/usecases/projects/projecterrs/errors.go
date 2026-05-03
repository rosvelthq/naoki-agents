// Package projecterrs holds the typed sentinels that project-scoped
// use cases return so adapters (HTTP handlers, workers) can distinguish
// "not found" from generic infra failures without string matching.
package projecterrs

import "errors"

// ErrProjectNotFound is returned when ProjectRepository.GetByID yields
// no row for the requested (organization, project) pair. Handlers
// should map this to 404; everything else to 500.
var ErrProjectNotFound = errors.New("project not found")
