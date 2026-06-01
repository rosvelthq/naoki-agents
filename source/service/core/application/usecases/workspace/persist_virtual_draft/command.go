package persist_virtual_draft

import "naokiagents/service/core/application/interfaces"

// Command records one virtual draft write. CanonicalYAML must already be
// parser-validated and marshaled to canonical form by the proposer (or
// any future tool loop) before this use case runs.
type Command struct {
	interfaces.UseCaseBaseCommand
	RepoID        string
	CanonicalYAML []byte
}

// Response is intentionally empty — success is the absence of error.
type Response struct {
	interfaces.UseCaseBaseResponse
}
