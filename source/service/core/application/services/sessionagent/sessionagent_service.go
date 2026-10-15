package sessionagent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/messageappend"
	agentlooptools "naokiagents/service/core/application/library/tools"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type service struct {
	writes     interfaces.AssistantWritesService // optional; SessionTools only
	lifecycle  interfaces.EnvironmentLifecycleService
	appRetrier interface {
		RetryApp(context.Context, string) error
	}
	supabase          interfaces.SupabaseIntegrationService
	jobs              interfaces.JobDispatchService
	tickets           output.TicketRepository
	trackers          output.TicketTrackerRepository
	links             output.VCSRepositoryLinkRepository
	repos             output.VCSRepositoryRepository
	installations     output.VCSInstallationRepository
	vcs               output.VCSProviderRegistry
	envs              output.EnvironmentRepository
	runtimeSettings   output.OrgRuntimeSettingsRepository
	ecosystems        agentlooptools.Provisioner
	llm               output.LLMClient
	loop              agentloopsvc.AgentLoop
	naokifilePars     output.NaokifileParser
	naokifileBuild    nfworkspace.BuildFunc
	webSearch         output.WebSearchProvider
	webFetch          output.WebFetchProvider
	mcpProvider       output.MCPProvider
	mcpServers        interfaces.MCPServersService
	envTTL            time.Duration
	bootWait          time.Duration
	environmentDomain string
	publicBaseURL     string
	persistAgent      interfaces.PersistAgentService
	userMemory        interfaces.UserMemoryService
	sessionMemory     interfaces.SessionMemoryService
	stateKeeper       interfaces.SessionStateKeeperService
	logger            output.Logger
}

// Deps wires session agent tool and loop dependencies.
type Deps struct {
	Writes     interfaces.AssistantWritesService
	Lifecycle  interfaces.EnvironmentLifecycleService
	AppRetrier interface {
		RetryApp(context.Context, string) error
	}
	Supabase        interfaces.SupabaseIntegrationService
	Jobs            interfaces.JobDispatchService
	Tickets         output.TicketRepository
	Trackers        output.TicketTrackerRepository
	Links           output.VCSRepositoryLinkRepository
	Repositories    output.VCSRepositoryRepository
	Installations   output.VCSInstallationRepository
	VCS             output.VCSProviderRegistry
	Envs            output.EnvironmentRepository
	RuntimeSettings output.OrgRuntimeSettingsRepository
	Provider        agentlooptools.Provisioner
	LLM             output.LLMClient
	Loop            agentloopsvc.AgentLoop
	NaokifileParser output.NaokifileParser
	NaokifileBuild  nfworkspace.BuildFunc
	// WebSearch/WebFetch let a session look things up while it works. Both are
	// optional: nil drops the tool rather than failing the turn.
	WebSearch output.WebSearchProvider
	WebFetch  output.WebFetchProvider
	// MCPProvider/MCPServers wire the organization MCP catalog. Both nil (the
	// kill-switch) drops the meta-tools; the catalog tools ride on Writes.
	MCPProvider       output.MCPProvider
	MCPServers        interfaces.MCPServersService
	EnvTTL            time.Duration
	BootWait          time.Duration
	EnvironmentDomain string
	PublicBaseURL     string
	// PersistAgent judges commit/push per workspace after each turn (× N).
	// Nil → emergency gitpersist only. Persist itself is not optional.
	PersistAgent interfaces.PersistAgentService

	// Optional memory: naoki_remember_preference, and the session's memory
	// tools. Nil leaves the tool surface as without memory.
	UserMemory    interfaces.UserMemoryService
	SessionMemory interfaces.SessionMemoryService

	// StateKeeper folds every finished turn into the session's state (title,
	// summary, pending…) outside the turn. Nil keeps no state.
	StateKeeper interfaces.SessionStateKeeperService
	Logger      output.Logger
}

func NewService(d Deps) interfaces.SessionAgentService {
	if d.Tickets == nil || d.Trackers == nil || d.Links == nil {
		panic("sessionagent: ticket/tracker/link repositories are required")
	}
	if d.Loop == nil {
		panic("sessionagent: agent loop is required")
	}
	if d.EnvTTL <= 0 {
		d.EnvTTL = 6 * time.Hour
	}
	if d.BootWait <= 0 {
		d.BootWait = 15 * time.Minute
	}
	return &service{
		writes:            d.Writes,
		lifecycle:         d.Lifecycle,
		appRetrier:        d.AppRetrier,
		supabase:          d.Supabase,
		jobs:              d.Jobs,
		tickets:           d.Tickets,
		trackers:          d.Trackers,
		links:             d.Links,
		repos:             d.Repositories,
		installations:     d.Installations,
		vcs:               d.VCS,
		envs:              d.Envs,
		runtimeSettings:   d.RuntimeSettings,
		ecosystems:        d.Provider,
		llm:               d.LLM,
		loop:              d.Loop,
		naokifilePars:     d.NaokifileParser,
		naokifileBuild:    d.NaokifileBuild,
		webSearch:         d.WebSearch,
		webFetch:          d.WebFetch,
		mcpProvider:       d.MCPProvider,
		mcpServers:        d.MCPServers,
		envTTL:            d.EnvTTL,
		bootWait:          d.BootWait,
		environmentDomain: d.EnvironmentDomain,
		publicBaseURL:     d.PublicBaseURL,
		persistAgent:      d.PersistAgent,
		userMemory:        d.UserMemory,
		sessionMemory:     d.SessionMemory,
		stateKeeper:       d.StateKeeper,
		logger:            d.Logger,
	}
}

func (s *service) RunTurn(ctx context.Context, req interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	ctx = agentlooptools.WithReader(ctx, "session:"+req.ThreadID+":agent:session")
	if err := s.waitIfBooting(ctx, req); err != nil {
		return interfaces.SessionAgentTurnResult{}, err
	}
	s.syncBaseBeforeTurn(ctx, req)

	tools, err := s.tools(ctx, toolsRequest{
		AccountID: req.AccountID,
		Ticket:    req.Ticket,
		ProjectID: req.ProjectID,
		OrgID:     req.OrgID,
		Events:    req.Events,
		ThreadID:  req.ThreadID,
		TurnID:    req.TurnID,
		MemoryUse: req.MemoryUse,
	})
	if err != nil {
		return interfaces.SessionAgentTurnResult{}, err
	}
	llm := req.LLM
	if llm == nil {
		llm = s.llm
	}
	if llm == nil {
		return interfaces.SessionAgentTurnResult{}, fmt.Errorf("sessionagent: llm client is required")
	}
	if s.sessionMemory != nil && req.MemoryUse != nil {
		defer func() {
			if err := s.sessionMemory.RecordUse(context.WithoutCancel(ctx), req.OrgID, req.MemoryUse.IDs()); err != nil && s.logger != nil {
				s.logger.Log(domainlog.NewWarn("session: memory: usage counters not saved", domainlog.Fields("error", err.Error())))
			}
		}()
	}

	events := &agentloopsvc.RunEvents{
		OnContentDelta:      req.Events.OnContentDelta,
		PullInboundMessages: req.Events.PullInboundMessages,
		ShouldStop:          req.Events.ShouldStop,
	}
	toolIndex := make(map[string]messageappend.ToolPreviewer, len(tools))
	for _, t := range tools {
		toolIndex[t.Schema().Name] = t
	}
	metaBuilder := messageappend.New(toolIndex)
	if req.Events.OnConversationAppend != nil {
		inner := req.Events.OnConversationAppend
		events.OnConversationAppend = func(c context.Context, msg output.LLMMessage) error {
			metaBuilder.Observe(msg)
			return inner(c, msg, metaBuilder.Meta(""))
		}
	}
	// Every call is recorded for the state keeper; the SSE chip is optional.
	// Do not SSE-announce tools while argument tokens are still streaming —
	// that paints act→speak. Speak (content flush) must land first; chips
	// appear when execution starts via OnToolCall.
	calls := &toolCallLog{}
	onStarted := req.Events.OnToolCallStarted
	events.OnToolCall = func(c context.Context, ev agentloopsvc.ToolCallEvent) {
		preview := ev.Call.Name
		if ev.Tool != nil {
			if value := strings.TrimSpace(ev.Tool.ToHumanString(ev.Call)); value != "" {
				preview = value
			}
		}
		calls.add(ev.Call.Name, preview)
		if onStarted != nil {
			onStarted(c, ev.Call.ID, ev.Call.Name, []byte(ev.Call.Arguments), preview)
		}
	}
	if req.Events.OnToolCallFinished != nil {
		onFinished := req.Events.OnToolCallFinished
		events.OnToolResult = func(c context.Context, ev agentloopsvc.ToolResultEvent) {
			onFinished(c, ev.Call.ID, toolCallStatus(ev.Output.Content, ev.Err), finishedPreview(ev.Output))
		}
	}

	result, err := s.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: withSystemSkills(req.History, tools, req.ProjectID),
		Tools:        tools,
		LLMClient:    llm,
		Options:      agentloopsvc.RunOptions{Model: req.Model},
		Events:       events,
		Usage: llmusage.Attribution{
			OrganizationID: req.OrgID,
			ProjectID:      req.ProjectID,
			AccountID:      req.AccountID,
			TurnKind:       llmusage.TurnKindSession,
			PlateKind:      llmusage.PlateThread,
			PlateID:        strings.TrimSpace(req.ThreadID),
			Model:          req.Model,
		},
	})
	if err != nil {
		return interfaces.SessionAgentTurnResult{}, err
	}
	final := result.FinalMessage
	persisted := s.persistFanout(ctx, req)
	var notes []string
	if persisted.Note != "" {
		final = appendPersistNote(final, persisted.Note)
		notes = append(notes, persisted.Note)
	}
	if note := s.ensureTicketPRs(ctx, req); note != "" {
		final = appendPersistNote(final, note)
		notes = append(notes, note)
	}
	s.keepState(ctx, req, string(result.StopReason), result.FinalMessage, strings.Join(notes, "\n"), calls.list())
	return interfaces.SessionAgentTurnResult{
		StopReason:         string(result.StopReason),
		ProviderErr:        result.ProviderErr,
		FinalMessage:       final,
		TokensUsed:         result.TokensUsed,
		CreditsScaled:      result.CreditsScaled,
		CreditsScaleFactor: result.CreditsScaleFactor,
		PlateTokensUsed:    result.PlateTokensUsed,
		PlateCreditsScaled: result.PlateCreditsScaled,
		HeadSHA:            persisted.HeadSHA,
		Branch:             persisted.Branch,
	}, nil
}

// ensureTicketPRs makes sure the platform-owned execution PR exists (idempotent).
// Same ownership model as TICKETS_EXECUTION publish — not an agent tool.
func (s *service) ensureTicketPRs(ctx context.Context, req interfaces.SessionAgentTurnRequest) string {
	if s.vcs == nil || s.installations == nil || s.links == nil || req.Ticket == nil || s.envs == nil {
		return ""
	}
	active, err := s.envs.GetActiveByTicketID(ctx, req.Ticket.ID)
	if err != nil || active == nil || active.Status != domainenvironment.StatusRunning {
		return ""
	}
	tracker, err := s.trackers.GetByID(ctx, req.Ticket.TicketTrackerID)
	if err != nil || tracker == nil {
		return ""
	}
	projectID := req.ProjectID
	if projectID == "" {
		projectID = tracker.ProjectID
	}
	rows, err := s.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil || len(rows) == 0 {
		return ""
	}
	branch := execbranch.Name(req.Ticket.ID)
	title := fmt.Sprintf("[naoki] %s", branch)
	if name := strings.TrimSpace(req.Ticket.Name); name != "" {
		title = fmt.Sprintf("[naoki] %s", name)
	}
	var notes []string
	for _, row := range rows {
		owner, name, err := execbranch.SplitFullName(row.Repository.FullName)
		if err != nil {
			continue
		}
		instRID := row.Repository.InstallationRID
		if instRID == "" && s.installations != nil {
			if inst, ierr := s.installations.GetByID(ctx, row.Repository.InstallationID); ierr == nil && inst != nil {
				instRID = inst.InstallationRID
			}
		}
		if instRID == "" {
			continue
		}
		provider, err := s.vcs.ForInstallation(ctx, instRID)
		if err != nil {
			notes = append(notes, fmt.Sprintf("ensure PR %s failed: %v", row.Repository.FullName, err))
			continue
		}
		base := strings.TrimSpace(row.Link.DefaultBranch)
		if base == "" {
			base = "main"
		}
		res, err := ensurepr.Ensure(ctx, provider, ensurepr.Input{
			Owner: owner, Repo: name,
			HeadBranch: branch, BaseBranch: base,
			Title: title,
			Body:  "Naoki execution branch for this ticket. Work in progress — the platform updates this PR as work lands.",
		})
		if err != nil {
			notes = append(notes, fmt.Sprintf("ensure PR %s failed: %v", row.Repository.FullName, err))
			continue
		}
		if res.Created {
			notes = append(notes, fmt.Sprintf("opened PR %s", res.URL))
		} else {
			notes = append(notes, fmt.Sprintf("PR %s", res.URL))
		}
	}
	return strings.Join(notes, "\n")
}

func appendPersistNote(final, note string) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return final
	}
	final = strings.TrimSpace(final)
	if final == "" {
		return note
	}
	return final + "\n\n[" + note + "]"
}

func (s *service) waitIfBooting(ctx context.Context, req interfaces.SessionAgentTurnRequest) error {
	if s.envs == nil || req.Ticket == nil {
		return nil
	}
	active, err := s.envs.GetActiveByTicketID(ctx, req.Ticket.ID)
	if err != nil {
		return err
	}
	if active == nil {
		return nil
	}
	switch active.Status {
	case domainenvironment.StatusBooting, domainenvironment.StatusPending, domainenvironment.StatusRebooting:
		_, err := s.waitEnvironmentReady(ctx, req.Ticket.ID, active.ID, req.Events)
		return err
	default:
		return nil
	}
}
