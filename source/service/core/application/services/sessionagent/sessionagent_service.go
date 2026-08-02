package sessionagent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/messageappend"
	"naokiagents/service/core/application/library/sessionworkspace"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

type service struct {
	writes            interfaces.AssistantWritesService // optional; InteractionTools only
	lifecycle         interfaces.EnvironmentLifecycleService
	tickets           output.TicketRepository
	trackers          output.TicketTrackerRepository
	links             output.VCSRepositoryLinkRepository
	installations     output.VCSInstallationRepository
	vcs               output.VCSProviderRegistry
	envs              output.EnvironmentRepository
	provider          output.EnvironmentsProvider
	llm               output.LLMClient
	loop              agentloopsvc.AgentLoop
	naokifilePars     output.NaokifileParser
	naokifileBuild    nfworkspace.BuildFunc
	envTTL            time.Duration
	bootWait          time.Duration
	environmentDomain string
	publicBaseURL     string
}

// Deps wires session agent tool and loop dependencies.
type Deps struct {
	Writes            interfaces.AssistantWritesService
	Lifecycle         interfaces.EnvironmentLifecycleService
	Tickets           output.TicketRepository
	Trackers          output.TicketTrackerRepository
	Links             output.VCSRepositoryLinkRepository
	Installations     output.VCSInstallationRepository
	VCS               output.VCSProviderRegistry
	Envs              output.EnvironmentRepository
	Provider          output.EnvironmentsProvider
	LLM               output.LLMClient
	Loop              agentloopsvc.AgentLoop
	NaokifileParser   output.NaokifileParser
	NaokifileBuild    nfworkspace.BuildFunc
	EnvTTL            time.Duration
	BootWait          time.Duration
	EnvironmentDomain string
	PublicBaseURL     string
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
		tickets:           d.Tickets,
		trackers:          d.Trackers,
		links:             d.Links,
		installations:     d.Installations,
		vcs:               d.VCS,
		envs:              d.Envs,
		provider:          d.Provider,
		llm:               d.LLM,
		loop:              d.Loop,
		naokifilePars:     d.NaokifileParser,
		naokifileBuild:    d.NaokifileBuild,
		envTTL:            d.EnvTTL,
		bootWait:          d.BootWait,
		environmentDomain: d.EnvironmentDomain,
		publicBaseURL:     d.PublicBaseURL,
	}
}

func (s *service) RunTurn(ctx context.Context, req interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	if err := s.waitIfBooting(ctx, req); err != nil {
		return interfaces.SessionAgentTurnResult{}, err
	}

	tools, err := s.tools(ctx, toolsRequest{
		AccountID: req.AccountID,
		Ticket:    req.Ticket,
		ProjectID: req.ProjectID,
		OrgID:     req.OrgID,
		Events:    req.Events,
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

	events := &agentloopsvc.RunEvents{
		OnContentDelta: req.Events.OnContentDelta,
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
	if req.Events.OnToolCallStarted != nil {
		onStarted := req.Events.OnToolCallStarted
		events.OnToolCall = func(c context.Context, ev agentloopsvc.ToolCallEvent) {
			onStarted(c, ev.Call.ID, ev.Call.Name, []byte(ev.Call.Arguments))
		}
	}
	if req.Events.OnToolCallFinished != nil {
		onFinished := req.Events.OnToolCallFinished
		events.OnToolResult = func(c context.Context, ev agentloopsvc.ToolResultEvent) {
			onFinished(c, ev.Call.ID, toolCallStatus(ev.Output.Content, ev.Err), ev.Output.ToHumanString())
		}
	}

	result, err := s.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: withSystemSkills(req.History, tools, req.ProjectID),
		Tools:        tools,
		LLMClient:    llm,
		Options:      agentloopsvc.RunOptions{Model: req.Model},
		Events:       events,
	})
	if err != nil {
		return interfaces.SessionAgentTurnResult{}, err
	}
	final := result.FinalMessage
	if note := s.persistSessionWorkspaces(ctx, req); note != "" {
		final = appendPersistNote(final, note)
	}
	if note := s.ensureTicketPRs(ctx, req); note != "" {
		final = appendPersistNote(final, note)
	}
	return interfaces.SessionAgentTurnResult{
		StopReason:   string(result.StopReason),
		FinalMessage: final,
		TokensUsed:   result.TokensUsed,
		CostUSD:      result.CostUSD,
	}, nil
}

// persistSessionWorkspaces force-pushes dirty/unpushed work after every turn.
// Environments are ephemeral; waiting for the user to ask for commit risks data loss.
func (s *service) persistSessionWorkspaces(ctx context.Context, req interfaces.SessionAgentTurnRequest) string {
	if s.envs == nil || s.provider == nil || req.Ticket == nil {
		return ""
	}
	group := sessionworkspace.NewGroup(req.Ticket.ID, s.envs, s.provider)
	envs := group.Environments()
	if len(envs) == 0 {
		return ""
	}
	var notes []string
	for name, env := range envs {
		res, err := gitpersist.Persist(ctx, env, gitpersist.Options{
			Message: gitpersist.DefaultSessionMessage,
			Force:   true,
		})
		if err != nil {
			notes = append(notes, fmt.Sprintf("auto-persist %s failed: %v", name, err))
			continue
		}
		if res.Committed || res.Pushed {
			notes = append(notes, fmt.Sprintf(
				"auto-persist %s: committed=%v pushed=%v branch=%s head=%s",
				name, res.Committed, res.Pushed, res.Branch, res.HeadSHA,
			))
		}
	}
	return strings.Join(notes, "\n")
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
