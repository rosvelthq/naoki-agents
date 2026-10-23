package promptresolver

import (
	"context"
	"fmt"
	"strings"

	agenticprompt "naokiagents/service/core/application/library/agenticprompt"
	"naokiagents/service/core/application/library/systemskill"
	decompprompt "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process/library"
	evalprompt "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	execprompt "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type Service interface {
	ResolveSystem(ctx context.Context, in Input) (string, error)
	ResolveDirectives(ctx context.Context, in Input) (string, error)
}

type service struct {
	agents     output.OrgAgentRepository
	skills     output.OrgSkillRepository
	directives output.OrgDirectiveRepository
}

func NewService(
	agents output.OrgAgentRepository,
	skills output.OrgSkillRepository,
	directives output.OrgDirectiveRepository,
) Service {
	return &service{agents: agents, skills: skills, directives: directives}
}

func (s *service) ResolveSystem(ctx context.Context, in Input) (string, error) {
	if in.AgentID == "" {
		return "", fmt.Errorf("agent_id is required")
	}

	agent, err := s.agents.GetByID(ctx, in.AgentID)
	if err != nil {
		return "", fmt.Errorf("get agent: %w", err)
	}
	if agent == nil {
		return "", fmt.Errorf("%w: %s", organization.ErrAgentNotFound, in.AgentID)
	}
	if agent.Status != organization.AgentStatusActive {
		return "", fmt.Errorf("%w: %s", organization.ErrAgentNotActive, in.AgentID)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Agent: %s\n\n%s\n", agent.Name, strings.TrimSpace(agent.Description))

	// Built-in skills come first so org-authored skills that follow can refine
	// them. They attach off the tools this turn actually mounted, which is why
	// Input carries ToolNames.
	b.WriteString(systemskill.Render(systemskill.NewCtx(in.JobKind, in.ProjectID, in.ToolNames)))

	skillIDs, err := s.agents.ListSkillIDs(ctx, in.AgentID)
	if err != nil {
		return "", fmt.Errorf("list agent skills: %w", err)
	}
	for _, sid := range skillIDs {
		sk, err := s.skills.GetByID(ctx, sid)
		if err != nil {
			return "", fmt.Errorf("get skill %s: %w", sid, err)
		}
		if sk == nil {
			continue
		}
		b.WriteString("\n## Skill: ")
		b.WriteString(sk.Name)
		b.WriteString("\n\n")
		b.WriteString(strings.TrimSpace(sk.Content))
		b.WriteString("\n")
	}

	appendJobSystemFrame(&b, in)

	directives, err := s.ResolveDirectives(ctx, in)
	if err != nil {
		return "", err
	}
	b.WriteString(directives)

	if in.JobKind == string(job.KindExecution) {
		appendExecutionContext(&b, in.Ticket, in.EvaluationSummary, in.Workspaces)
	}
	if in.JobKind == agenticprompt.JobKind {
		b.WriteString(agenticprompt.TicketContext(in.Ticket))
	}

	return strings.TrimSpace(b.String()), nil
}

// ResolveDirectives loads and renders the same scoped directives for agent and
// built-in session prompts. No agent catalog entry is required for sessions.
func (s *service) ResolveDirectives(ctx context.Context, in Input) (string, error) {
	var b strings.Builder
	all, err := s.directives.ListByOrganization(ctx)
	if err != nil {
		return "", fmt.Errorf("list directives: %w", err)
	}

	matched := make([]organization.Directive, 0, len(all))
	for _, d := range all {
		if organization.IsLegacySeededDirective(d.Name) {
			continue
		}
		if !organization.MatchesDirectiveRel(d.Rel, in.AgentID, in.ProjectID, in.RepoLinkIDs, in.JobKind) {
			continue
		}
		if !purposeMatchesDirective(d, in.Ticket, in.JobKind) {
			continue
		}
		matched = append(matched, d)
	}

	for _, kind := range []organization.DirectiveKind{
		organization.DirectiveWorkflow,
		organization.DirectiveGuide,
		organization.DirectiveRule,
		organization.DirectiveConvention,
		organization.DirectiveCommand,
	} {
		for _, d := range matched {
			if d.Kind != kind {
				continue
			}
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			b.WriteString("\n")
			b.WriteString(strings.TrimSpace(d.Content))
			b.WriteString("\n")
		}
	}

	return b.String(), nil
}

func purposeMatchesDirective(d organization.Directive, t *ticket.Ticket, jobKind string) bool {
	if jobKind != string(job.KindExecution) || d.Kind != organization.DirectiveGuide {
		return true
	}
	switch d.Name {
	case organization.DefaultDirectiveNameExecImplementationCommit:
		return t == nil || t.Purpose != ticket.PurposeInvestigation
	case organization.DefaultDirectiveNameExecInvestigation:
		return t != nil && t.Purpose == ticket.PurposeInvestigation
	default:
		return true
	}
}

func appendJobSystemFrame(b *strings.Builder, in Input) {
	switch in.JobKind {
	case string(job.KindEvaluation):
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(evalprompt.SystemPrompt))
		b.WriteString("\n")
	case string(job.KindDecomposition):
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(decompprompt.SystemPrompt))
		b.WriteString("\n")
	case string(job.KindExecution):
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(execprompt.ExecutionSystemFrame()))
		if in.Ticket != nil && in.Ticket.Purpose == ticket.PurposeInvestigation {
			b.WriteString(execprompt.InvestigationGuidance())
		} else {
			b.WriteString(execprompt.ImplementationCommitGuidance())
		}
		b.WriteString("\n")
	case agenticprompt.JobKind:
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(agenticprompt.SystemFrame))
		b.WriteString("\n")
	}
}

func appendExecutionContext(b *strings.Builder, t *ticket.Ticket, evaluationSummary string, workspaces []execprompt.WorkspaceCatalogEntry) {
	b.WriteString("\n\n## Ticket\n")
	if t != nil {
		fmt.Fprintf(b, "ID: %s\nTitle: %s\n\n%s\n",
			t.ID, strings.TrimSpace(t.Name), strings.TrimSpace(t.Description))
	}
	if strings.TrimSpace(evaluationSummary) != "" {
		b.WriteString("\n## Implementation plan (from evaluation)\n")
		b.WriteString(strings.TrimSpace(evaluationSummary))
		b.WriteString("\n")
	}
	if len(workspaces) > 0 {
		b.WriteString("\n## Workspaces\n")
		b.WriteString("Use the name (first column) as the `workspace` argument on every tool call.\n\n")
		for _, w := range workspaces {
			fmt.Fprintf(b, "- `%s` — %s · default branch `%s`",
				w.Name, w.FullName, w.DefaultBranch)
			if len(w.Workflows) > 0 {
				fmt.Fprintf(b, " · workflows: %s", strings.Join(w.Workflows, ", "))
			}
			b.WriteByte('\n')
		}
	}
}
