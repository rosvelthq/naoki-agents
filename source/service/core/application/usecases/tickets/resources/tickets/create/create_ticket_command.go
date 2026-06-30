package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID       string
	TrackerID       string
	Name            string
	Description     string
	Priority        *int
	AssignedAgentID *string
	Status          *string
}
