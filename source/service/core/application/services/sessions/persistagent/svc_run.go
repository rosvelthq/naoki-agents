package persistagent

import (
	"context"
	"strings"

	"naokiagents/service/core/application/interfaces"
	emergencypersist "naokiagents/service/core/application/library/gitpersist"
	agentlooptools "naokiagents/service/core/application/library/tools"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	persistlib "naokiagents/service/core/application/services/sessions/persistagent/library"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

func (s *service) Run(ctx context.Context, in interfaces.PersistAgentInput) (interfaces.PersistAgentResult, error) {
	if in.Environment == nil {
		return interfaces.PersistAgentResult{
			Action:  interfaces.PersistActionFailed,
			Failure: "environment is nil",
		}, nil
	}
	ws := strings.TrimSpace(in.WorkspacePath)
	if ws == "" {
		ws = agentlooptools.WorkspacePath
	}
	timeout := s.timeout
	if in.Timeout > 0 {
		timeout = in.Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	needed, _, err := emergencypersist.NeedsPersist(ctx, in.Environment)
	if err != nil {
		return interfaces.PersistAgentResult{
			Action:  interfaces.PersistActionFailed,
			Failure: err.Error(),
		}, nil
	}
	if !needed {
		return interfaces.PersistAgentResult{Action: interfaces.PersistActionSkip}, nil
	}

	// Optional env override → turn model → sessions default.
	model := strings.TrimSpace(s.model)
	if model == "" {
		model = strings.TrimSpace(in.Model)
	}
	if model == "" {
		model = strings.TrimSpace(s.defaultModel)
	}
	if model == "" {
		return interfaces.PersistAgentResult{
			Action:  interfaces.PersistActionFailed,
			Failure: "persist agent model is empty (strict routing requires provider/model)",
		}, nil
	}

	state := &runState{}
	tools := s.tools(in.Environment, ws, state, in.RefreshRemoteURL)

	result, err := s.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: persistlib.SystemPrompt},
			{Role: output.LLMRoleUser, Content: "Analyze the dirty or unpushed workspace and persist safe changes (commit_and_push) or reject."},
		},
		Tools:     tools,
		LLMClient: s.llm,
		Options: agentloopsvc.RunOptions{
			Model:         model,
			MaxIterations: 20,
			MaxWallClock:  timeout,
		},
		Usage: persistUsage(in, model),
	})
	if err != nil {
		return interfaces.PersistAgentResult{
			Action:  interfaces.PersistActionFailed,
			Failure: err.Error(),
		}, nil
	}

	if state.commit != nil {
		return interfaces.PersistAgentResult{
			Action:        interfaces.PersistActionCommit,
			CommitMessage: state.commit.Message,
			CommitSHA:     state.commit.SHA,
			Branch:        state.commit.Branch,
			IgnoreAdded:   append([]string(nil), state.ignoreAdded...),
		}, nil
	}
	if state.reject != nil {
		return interfaces.PersistAgentResult{
			Action:       interfaces.PersistActionReject,
			RejectReason: state.reject.Reason,
			IgnoreAdded:  append([]string(nil), state.ignoreAdded...),
		}, nil
	}
	if state.skip {
		return interfaces.PersistAgentResult{
			Action:      interfaces.PersistActionSkip,
			IgnoreAdded: append([]string(nil), state.ignoreAdded...),
		}, nil
	}
	if strings.Contains(result.FinalMessage, "REJECTED") {
		return interfaces.PersistAgentResult{
			Action:       interfaces.PersistActionReject,
			RejectReason: result.FinalMessage,
			IgnoreAdded:  append([]string(nil), state.ignoreAdded...),
		}, nil
	}

	failure := "persist agent did not commit or reject"
	if msg := strings.TrimSpace(result.FinalMessage); msg != "" {
		failure = failure + ": " + msg
	}
	return interfaces.PersistAgentResult{
		Action:      interfaces.PersistActionFailed,
		Failure:     failure,
		IgnoreAdded: append([]string(nil), state.ignoreAdded...),
	}, nil
}

func persistUsage(in interfaces.PersistAgentInput, model string) llmusage.Attribution {
	attr := llmusage.Attribution{
		OrganizationID: in.OrganizationID,
		ProjectID:      in.ProjectID,
		AccountID:      in.AccountID,
		TurnKind:       llmusage.TurnKindPersistAgent,
		Model:          model,
	}
	// Persist must not share the session chat thread plate (would inflate chat cost).
	if ticketID := strings.TrimSpace(in.TicketID); ticketID != "" {
		attr.PlateKind = llmusage.PlateTicket
		attr.PlateID = ticketID
	}
	return attr
}
