// Package supabasepreview decides whether a ticket's Supabase preview
// branches are ready to inject into a workspace, and which assignments still
// need a provision job. The job uses the org OAuth token — not Vite env vars.
package supabasepreview

import (
	"fmt"

	"naokiagents/service/core/domain/supabaseintegration"
)

// Evaluate returns whether every assignment is ready to resolve outputs.
// Failed reconnect/permission/unlink errors are terminal. Other non-ready
// rows are returned as pending assignment IDs for the provision worker.
func Evaluate(assignments []supabaseintegration.Assignment) (ready bool, pendingIDs []string, err error) {
	ready = true
	for _, assignment := range assignments {
		if assignment.Status == "ready" {
			continue
		}
		if assignment.Status == "failed" {
			switch assignment.LastErrorCode {
			case "needs_reconnect":
				return false, nil, fmt.Errorf("Supabase integration needs to be reconnected")
			case "missing_permission":
				return false, nil, fmt.Errorf("Supabase integration is missing permission to manage preview branches")
			case "resource_unlinked":
				return false, nil, fmt.Errorf("Supabase integration resource is unlinked")
			}
		}
		ready = false
		pendingIDs = append(pendingIDs, assignment.ID)
	}
	return ready, pendingIDs, nil
}
