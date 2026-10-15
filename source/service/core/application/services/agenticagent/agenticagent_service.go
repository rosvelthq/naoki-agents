package agenticagent

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/messageappend"
	agentlooptools "naokiagents/service/core/application/library/tools"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// service runs mention-triggered agentic turns (D-11): the turn itself is
// light — reason, call tools, report — and delegates heavy work to the
// pipeline via job dispatch. It never boots a workspace (that stays in
// Sessions and execution jobs; the code-change "session-style" tool is a
// follow-up, see R-A).
type service struct {
	reads    interfaces.AssistantReadsService
	writes   interfaces.AssistantWritesService
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	dispatch interfaces.JobDispatchService // nil when jobs are disabled
	llm      output.LLMClient
	loop     agentloopsvc.AgentLoop

	webSearch   output.WebSearchProvider
	webFetch    output.WebFetchProvider
	mcpProvider output.MCPProvider
	mcpServers  interfaces.MCPServersService
	// envs/provider expose the ticket's already-running environment read-only.
	// A turn never provisions one: when the ticket has no RUNNING environment
	// the git tools answer with the workspace-missing hint.
	envs       output.EnvironmentRepository
	ecosystems agentlooptools.Provisioner
}

// Deps wires agentic turn tool and loop dependencies.
type Deps struct {
	Reads    interfaces.AssistantReadsService
	Writes   interfaces.AssistantWritesService
	Tickets  output.TicketRepository
	Trackers output.TicketTrackerRepository
	Dispatch interfaces.JobDispatchService
	LLM      output.LLMClient
	Loop     agentloopsvc.AgentLoop
	// WebSearch/WebFetch/MCP are optional: nil drops the tool, it never fails
	// the turn.
	WebSearch   output.WebSearchProvider
	WebFetch    output.WebFetchProvider
	MCPProvider output.MCPProvider
	MCPServers  interfaces.MCPServersService
	// Envs/Provider are read-only here — see the service field comment.
	Envs     output.EnvironmentRepository
	Provider agentlooptools.Provisioner
}

func NewService(d Deps) interfaces.AgenticAgentService {
	if d.Reads == nil || d.Writes == nil {
		panic("agenticagent: reads/writes services are required")
	}
	if d.Tickets == nil || d.Trackers == nil {
		panic("agenticagent: ticket/tracker repositories are required")
	}
	if d.Loop == nil {
		panic("agenticagent: agent loop is required")
	}
	return &service{
		reads:    d.Reads,
		writes:   d.Writes,
		tickets:  d.Tickets,
		trackers: d.Trackers,
		dispatch: d.Dispatch,
		llm:      d.LLM,
		loop:     d.Loop,

		webSearch:   d.WebSearch,
		webFetch:    d.WebFetch,
		mcpProvider: d.MCPProvider,
		mcpServers:  d.MCPServers,
		envs:        d.Envs,
		ecosystems:  d.Provider,
	}
}

func (s *service) RunTurn(ctx context.Context, req interfaces.AgenticAgentTurnRequest) (interfaces.AgenticAgentTurnResult, error) {
	if req.Ticket == nil {
		return interfaces.AgenticAgentTurnResult{}, fmt.Errorf("agenticagent: ticket is required")
	}
	agentID := "agentic"
	if req.Agent != nil {
		agentID = req.Agent.ID
	}
	ctx = agentlooptools.WithReader(ctx, "agentic:"+req.Ticket.ID+":agent:"+agentID)
	llm := req.LLM
	if llm == nil {
		llm = s.llm
	}
	if llm == nil {
		return interfaces.AgenticAgentTurnResult{}, fmt.Errorf("agenticagent: llm client is required")
	}

	tools := s.tools(req)
	toolIndex := make(map[string]messageappend.ToolPreviewer, len(tools))
	for _, t := range tools {
		toolIndex[t.Schema().Name] = t
	}
	metaBuilder := messageappend.New(toolIndex)

	var onAppend func(context.Context, output.LLMMessage) error
	if req.Events.OnConversationAppend != nil {
		inner := req.Events.OnConversationAppend
		onAppend = func(c context.Context, msg output.LLMMessage) error {
			metaBuilder.Observe(msg)
			return inner(c, msg, metaBuilder.Meta(""))
		}
	}

	events := &agentloopsvc.RunEvents{
		OnConversationAppend: onAppend,
		OnContentDelta:       req.Events.OnContentDelta,
		ShouldStop:           req.Events.ShouldStop,
	}
	if req.Events.OnToolCallStarted != nil {
		onStarted := req.Events.OnToolCallStarted
		events.OnToolCall = func(c context.Context, ev agentloopsvc.ToolCallEvent) {
			preview := ev.Call.Name
			if ev.Tool != nil {
				if value := strings.TrimSpace(ev.Tool.ToHumanString(ev.Call)); value != "" {
					preview = value
				}
			}
			onStarted(c, ev.Call.ID, ev.Call.Name, []byte(ev.Call.Arguments), preview)
		}
	}
	if req.Events.OnToolCallFinished != nil {
		onFinished := req.Events.OnToolCallFinished
		events.OnToolResult = func(c context.Context, ev agentloopsvc.ToolResultEvent) {
			onFinished(c, ev.Call.ID, toolCallStatus(ev.Output.Content, ev.Err), ev.Output.ToHumanString())
		}
	}

	result, err := s.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation(req.History),
		Tools:        tools,
		LLMClient:    llm,
		Options:      agentloopsvc.RunOptions{Model: req.Model},
		Events:       events,
		Usage: llmusage.Attribution{
			OrganizationID: req.Ticket.OrganizationID,
			ProjectID:      req.ProjectID,
			AccountID:      req.AccountID,
			TurnKind:       llmusage.TurnKindAgentic,
			PlateKind:      llmusage.PlateTicket,
			PlateID:        req.Ticket.ID,
			Model:          req.Model,
		},
	})
	if err != nil {
		return interfaces.AgenticAgentTurnResult{}, err
	}
	return interfaces.AgenticAgentTurnResult{
		StopReason:         string(result.StopReason),
		ProviderErr:        result.ProviderErr,
		FinalMessage:       result.FinalMessage,
		TokensUsed:         result.TokensUsed,
		CreditsScaled:      result.CreditsScaled,
		CreditsScaleFactor: result.CreditsScaleFactor,
		PlateTokensUsed:    result.PlateTokensUsed,
		PlateCreditsScaled: result.PlateCreditsScaled,
	}, nil
}
