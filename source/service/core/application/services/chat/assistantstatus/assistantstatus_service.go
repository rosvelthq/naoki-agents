// Package assistantstatus answers "where do things stand?" for the assistant:
// naoki_status lists the tickets and sessions that moved since a moment, with
// each session's latest state, whether it waits for the user and whether it
// is ready for review. Nothing is stored for it; it is read from the work.
package assistantstatus

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// StateReader reads the newest state event of each session thread.
type StateReader interface {
	LatestEvents(ctx context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error)
}

type service struct {
	work     output.WorkStatusRepository
	states   StateReader
	accounts output.AccountRepository
	log      output.Logger
	now      func() time.Time
}

var _ interfaces.AssistantStatusService = (*service)(nil)

// NewService wires naoki_status. work and states are required; accounts is
// optional (without it people are named by id).
func NewService(work output.WorkStatusRepository, states StateReader, accounts output.AccountRepository, log output.Logger) interfaces.AssistantStatusService {
	if work == nil {
		panic("assistant status: work status repository is required")
	}
	if states == nil {
		panic("assistant status: state reader is required")
	}
	if log == nil {
		log = output.Discard
	}
	return &service{work: work, states: states, accounts: accounts, log: log, now: time.Now}
}

// Tools binds naoki_status to the person asking and their organization. The
// organization is never read from the model's arguments.
func (s *service) Tools(accountID, organizationID string) []agentloopsvc.Tool {
	if accountID == "" || organizationID == "" {
		return nil
	}
	return []agentloopsvc.Tool{&statusTool{svc: s, accountID: accountID, orgID: organizationID}}
}
