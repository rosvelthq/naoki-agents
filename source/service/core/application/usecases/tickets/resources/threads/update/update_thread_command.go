package update

import "naokiagents/service/core/application/interfaces"

// Command patches a thread. Nil pointer fields are left unchanged; a non-nil
// MemberIDs replaces the full member set.
type Command struct {
	interfaces.UseCaseBaseCommand
	ThreadID        string
	Name            *string
	AssignedAgentID *string
	ClearAgent      bool // set the assigned agent to none
	MemberIDs       *[]string
}
