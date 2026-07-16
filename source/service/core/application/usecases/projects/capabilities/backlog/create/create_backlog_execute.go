package create

import (
	"context"
	"fmt"
	"strings"

	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/domain/backlog"
	domorganization "naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.Name) == "" {
		return Response{}, fmt.Errorf("name is required")
	}

	// 1. Create the project (also creates the default ticket tracker).
	projectResp, err := uc.createProject.Execute(ctx, createproject.Command{
		Name: cmd.Name,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create project: %w", err)
	}

	// 2. Find the tracker that was created with the project.
	trackerList, _, err := uc.trackers.ListByProject(ctx, projectResp.ID, 0, 1)
	if err != nil {
		return Response{}, fmt.Errorf("list trackers: %w", err)
	}
	if len(trackerList) == 0 {
		return Response{}, fmt.Errorf("no tracker found for project %s", projectResp.ID)
	}
	tracker := trackerList[0]

	// Link any MCP connections the user connected for this product so the new
	// project's expert agent and ticket loop can use them right away. Best-effort:
	// a failed link (e.g. an unknown name) must not abort an otherwise-good build.
	mcpLinked := uc.linkMCPServers(ctx, cmd.MCPServerNames, projectResp.ID)

	repositoryRefs, err := uc.initializePlannedRepositories(ctx, cmd, projectResp.ID)
	if err != nil {
		return Response{}, err
	}

	agentResp, err := uc.createAgent.Execute(ctx, createagent.Command{
		Name:        buildExpertAgentName(cmd.Name),
		Description: buildExpertAgentProfile(cmd.Name, cmd.Description, cmd.Backlog, cmd.Clarifications, cmd.Repositories),
		Status:      domorganization.AgentStatusActive,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create expert agent: %w", err)
	}
	expertAgentID := agentResp.Agent.ID

	skillResp, err := uc.createSkill.Execute(ctx, createskill.Command{
		Name:        buildSkillName(cmd.Name),
		Description: fmt.Sprintf("Build playbook for %s: conventions, design/infra decisions, and the product plan.", cmd.Name),
		Content:     buildSkillContent(cmd.Name, cmd.Description, cmd.Backlog, cmd.Clarifications, cmd.Repositories),
	})
	if err != nil {
		return Response{}, fmt.Errorf("create build-playbook skill: %w", err)
	}
	if _, err := uc.linkSkill.Execute(ctx, linkskill.Command{
		AgentID: expertAgentID,
		SkillID: skillResp.Skill.ID,
	}); err != nil {
		return Response{}, fmt.Errorf("link build-playbook skill to agent: %w", err)
	}

	specializedSkills, err := uc.createSpecializedSkills(ctx, expertAgentID, cmd)
	if err != nil {
		return Response{}, err
	}

	var techSkillID, techSkillName string
	if techContent := buildTechSkillContent(cmd); techContent != "" {
		techSkillResp, err := uc.createSkill.Execute(ctx, createskill.Command{
			Name:        buildTechSkillName(cmd.Name),
			Description: fmt.Sprintf("Research-driven mastery of the technologies %s uses: official docs, versions/migrations, and infra pitfalls.", cmd.Name),
			Content:     techContent,
		})
		if err != nil {
			return Response{}, fmt.Errorf("create tech-stack skill: %w", err)
		}
		if _, err := uc.linkSkill.Execute(ctx, linkskill.Command{
			AgentID: expertAgentID,
			SkillID: techSkillResp.Skill.ID,
		}); err != nil {
			return Response{}, fmt.Errorf("link tech-stack skill to agent: %w", err)
		}
		techSkillID = techSkillResp.Skill.ID
		techSkillName = techSkillResp.Skill.Name
	}

	priority := priorityToInt(backlog.PriorityHigh)
	// The single build ticket is created as an INTERACTIVE workspace session so the
	// user lands in a live, iterable preview (chat-as-ticket) instead of a static
	// TO_DO ticket. It opens IN_PROGRESS with chat/worklog threads and session state.
	interactiveKind := string(ticket.KindInteractive)
	ticketResp, err := uc.createTicket.Execute(ctx, createticket.Command{
		AccountID:       cmd.AccountID,
		TrackerID:       tracker.ID,
		Name:            fmt.Sprintf("Build %s", cmd.Name),
		Description:     buildFatTicketDescription(cmd.Name, cmd.Description, cmd.Backlog, cmd.Clarifications, cmd.Repositories),
		Priority:        &priority,
		AssignedAgentID: &expertAgentID,
		Kind:            &interactiveKind,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create build session: %w", err)
	}

	return Response{
		ProjectID:               projectResp.ID,
		ProjectName:             projectResp.Name,
		TrackerID:               tracker.ID,
		TicketID:                ticketResp.ID,
		TicketKind:              ticketResp.Kind,
		ChatThreadID:            ticketResp.ChatThreadID,
		TicketsCreated:          1,
		AgentID:                 agentResp.Agent.ID,
		AgentName:               agentResp.Agent.Name,
		SkillID:                 skillResp.Skill.ID,
		SkillName:               skillResp.Skill.Name,
		TechSkillID:             techSkillID,
		TechSkillName:           techSkillName,
		SpecializedSkills:       specializedSkills,
		RepositoriesInitialized: repositoryRefs,
		MCPServersLinked:        mcpLinked,
	}, nil
}

// linkMCPServers grants the created project access to each named MCP connection
// (explicit N:N link, independent of is_all_projects). It is best-effort: unknown
// names or transient failures are skipped so project creation still succeeds.
// Returns the names that were linked successfully.
func (uc *UseCase) linkMCPServers(ctx context.Context, names []string, projectID string) []string {
	if uc.linkMCP == nil || len(names) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(names))
	linked := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if _, err := uc.linkMCP.Execute(ctx, mcplink.Command{Name: name, ProjectID: projectID}); err != nil {
			continue
		}
		linked = append(linked, name)
	}
	return linked
}

func (uc *UseCase) initializePlannedRepositories(ctx context.Context, cmd Command, projectID string) ([]RepositoryInitializationRef, error) {
	if uc.initializeRepo == nil {
		return nil, nil
	}

	repositories := normalizePlannedRepositories(cmd.Name, cmd.Description, cmd.Backlog.ProductType, cmd.Repositories)
	refs := make([]RepositoryInitializationRef, 0, len(repositories))
	for _, repo := range repositories {
		tmpl, err := uc.resolveTemplateForRepository(ctx, cmd, repo)
		if err != nil {
			return nil, fmt.Errorf("resolve template for repository %q: %w", repo.Name, err)
		}
		if tmpl == nil {
			return nil, fmt.Errorf("no template found for repository %q", repo.Name)
		}
		resp, err := uc.initializeRepo.Execute(ctx, initializerepo.Command{
			UserID:      cmd.AccountID,
			ProjectID:   projectID,
			TemplateID:  tmpl.ID,
			Name:        repo.Name,
			Description: firstNonEmpty(repo.Description, cmd.Description),
			Private:     true,
		})
		if err != nil {
			return nil, fmt.Errorf("initialize repository %q from template %s: %w", repo.Name, tmpl.ID, err)
		}
		refs = append(refs, RepositoryInitializationRef{
			Name:       repo.Name,
			Role:       repo.Role,
			TemplateID: tmpl.ID,
			JobID:      resp.JobID,
		})
	}
	return refs, nil
}

func buildSkillName(appName string) string {
	appName = strings.TrimSpace(appName)
	if appName == "" {
		return "Build Playbook"
	}
	return fmt.Sprintf("%s — Build Playbook", appName)
}

func buildSkillContent(appName, appDescription string, b backlog.Backlog, clarifications []Clarification, repositories []PlannedRepository) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# Build playbook — %s\n\n", appName))
	if appDescription != "" {
		sb.WriteString(appDescription)
		sb.WriteString("\n\n")
	}
	sb.WriteString("Apply this playbook while building the product. It captures the conventions and decisions confirmed with the user.\n")

	if pt := strings.TrimSpace(string(b.ProductType)); pt != "" {
		sb.WriteString(fmt.Sprintf("\n**Product type:** %s\n", pt))
	}
	if techs := collectTechStack(b); len(techs) > 0 {
		sb.WriteString(fmt.Sprintf("**Tech stack:** %s\n", strings.Join(techs, " · ")))
	}

	if decisions := renderClarifications(clarifications); decisions != "" {
		sb.WriteString("\n## Decisions confirmed with the user\n")
		sb.WriteString(decisions)
		sb.WriteString("\n")
	}

	if layout := buildLayoutRules(b.ProductType); layout != "" {
		sb.WriteString("\n")
		sb.WriteString(layout)
		sb.WriteString("\n")
	}

	if repoPlan := renderRepositoryPlan(repositories); repoPlan != "" {
		sb.WriteString("\n")
		sb.WriteString(repoPlan)
		sb.WriteString("\n")
	}

	if plan := renderFullPlan(b); plan != "" {
		sb.WriteString("\n## Product plan\n\n")
		sb.WriteString(plan)
	}

	return strings.TrimSpace(sb.String())
}

func buildExpertAgentName(appName string) string {
	appName = strings.TrimSpace(appName)
	if appName == "" {
		return "Lead Engineer"
	}
	return fmt.Sprintf("%s — Lead Engineer", appName)
}

func buildExpertAgentProfile(appName, appDescription string, b backlog.Backlog, clarifications []Clarification, repositories []PlannedRepository) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("You are the lead engineer for **%s**", appName))
	if appDescription != "" {
		sb.WriteString(fmt.Sprintf(" — %s", appDescription))
	}
	sb.WriteString(".\n\n")
	sb.WriteString("You own this product end to end and are expected to deliver it fully working and production quality. ")
	sb.WriteString("You are the domain expert for everything below: its architecture, its modules, its user stories, and its screens.\n\n")

	if pt := strings.TrimSpace(string(b.ProductType)); pt != "" {
		sb.WriteString(fmt.Sprintf("**Product type:** %s\n", pt))
	}
	if techs := collectTechStack(b); len(techs) > 0 {
		sb.WriteString(fmt.Sprintf("**Tech stack:** %s\n", strings.Join(techs, " · ")))
	}

	if decisions := renderClarifications(clarifications); decisions != "" {
		sb.WriteString("\n## Decisions confirmed with the user\n\n")
		sb.WriteString(decisions)
		sb.WriteString("\n")
	}

	if repoPlan := renderRepositoryPlan(repositories); repoPlan != "" {
		sb.WriteString("\n")
		sb.WriteString(repoPlan)
		sb.WriteString("\n")
	}

	if plan := renderFullPlan(b); plan != "" {
		sb.WriteString("\n## Product plan you own\n\n")
		sb.WriteString(plan)
	}

	return strings.TrimSpace(sb.String())
}

func buildFatTicketDescription(appName, appDescription string, b backlog.Backlog, clarifications []Clarification, repositories []PlannedRepository) string {
	var sb strings.Builder

	if appName != "" {
		sb.WriteString(fmt.Sprintf("We are building **%s**", appName))
		if appDescription != "" {
			sb.WriteString(fmt.Sprintf(" — %s", appDescription))
		}
		sb.WriteString(".\n\n")
	}

	repositories = normalizePlannedRepositories(appName, appDescription, b.ProductType, repositories)
	if len(repositories) > 1 {
		sb.WriteString("Build the complete product described below. This is one cohesive complex build ticket for the whole plan across the repositories listed below — ")
	} else {
		sb.WriteString("Build the complete product described below. This is one cohesive complex build ticket for the whole plan in the repository listed below — ")
	}
	sb.WriteString("implement every section, satisfy every user story, and ship every screen/route until the product is fully working.\n")
	sb.WriteString("The sections below are an ordered build checklist for one execution, not independently shippable workstreams. ")
	sb.WriteString("Execute them end to end as a single job — do not split this into separate tickets.\n")

	if repoPlan := renderRepositoryPlan(repositories); repoPlan != "" {
		sb.WriteString("\n")
		sb.WriteString(repoPlan)
		sb.WriteString("\n")
	}

	if decisions := renderClarifications(clarifications); decisions != "" {
		sb.WriteString("\n### Decisions confirmed with the user\n")
		sb.WriteString(decisions)
		sb.WriteString("\n")
	}

	if plan := renderFullPlan(b); plan != "" {
		sb.WriteString("\n")
		sb.WriteString(plan)
	}

	return strings.TrimSpace(sb.String())
}

func renderRepositoryPlan(repositories []PlannedRepository) string {
	if len(repositories) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("### Repository plan\n")
	for _, repo := range repositories {
		name := strings.TrimSpace(repo.Name)
		if name == "" {
			name = "repository"
		}
		sb.WriteString(fmt.Sprintf("- **%s**", name))
		if role := strings.TrimSpace(repo.Role); role != "" {
			sb.WriteString(fmt.Sprintf(" — %s", role))
		}
		details := make([]string, 0, 3)
		if pt := strings.TrimSpace(repo.ProductType); pt != "" {
			details = append(details, "product_type="+pt)
		}
		if hint := strings.TrimSpace(repo.TemplateHint); hint != "" {
			details = append(details, "template_hint="+hint)
		}
		if len(details) > 0 {
			sb.WriteString(fmt.Sprintf(" (%s)", strings.Join(details, "; ")))
		}
		if desc := strings.TrimSpace(repo.Description); desc != "" {
			sb.WriteString(fmt.Sprintf(": %s", desc))
		}
		if len(repositories) > 1 {
			sb.WriteString(" [distinct naoki file port]")
		}
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

func renderClarifications(clarifications []Clarification) string {
	var sb strings.Builder
	for _, c := range clarifications {
		q := strings.TrimSpace(c.Question)
		a := strings.TrimSpace(c.Answer)
		if q == "" || a == "" {
			continue
		}
		sb.WriteString(fmt.Sprintf("- **%s** %s\n", q, a))
	}
	return strings.TrimSpace(sb.String())
}

func renderFullPlan(b backlog.Backlog) string {
	var sb strings.Builder

	if len(b.Sections) > 0 {
		sb.WriteString("### Build checklist (in build order)\n")
		for _, sec := range b.Sections {
			if len(sec.Children) == 0 {
				continue
			}
			sb.WriteString(fmt.Sprintf("\n**%s**\n", sec.Title))
			for _, t := range sec.Children {
				line := fmt.Sprintf("- %s", t.Title)
				if t.Tech != "" {
					line += fmt.Sprintf(" — _%s_", t.Tech)
				}
				if t.Priority != "" {
					line += fmt.Sprintf(" (%s)", t.Priority)
				}
				sb.WriteString(line + "\n")
			}
		}
	}

	if len(b.Stories) > 0 {
		sb.WriteString("\n### User stories\n")
		for _, ss := range b.Stories {
			if len(ss.Children) == 0 {
				continue
			}
			sb.WriteString(fmt.Sprintf("\n**%s**\n", ss.Title))
			for _, si := range ss.Children {
				text := si.Description
				if text == "" {
					text = si.Title
				}
				sb.WriteString(fmt.Sprintf("- %s\n", text))
			}
		}
	}

	if len(b.Routes) > 0 {
		sb.WriteString("\n### Routes / screens\n")
		for _, rs := range b.Routes {
			if len(rs.Children) == 0 {
				continue
			}
			sb.WriteString(fmt.Sprintf("\n**%s**\n", rs.Title))
			for _, ri := range rs.Children {
				sb.WriteString(fmt.Sprintf("- %s\n", ri.Title))
			}
		}
	}

	return strings.TrimSpace(sb.String())
}

func collectTechStack(b backlog.Backlog) []string {
	seen := make(map[string]bool)
	var out []string
	for _, sec := range b.Sections {
		for _, t := range sec.Children {
			for _, part := range strings.Split(t.Tech, "·") {
				p := strings.TrimSpace(part)
				if p == "" || seen[p] {
					continue
				}
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// productTypeToPackageID maps a backlog product type to the canonical template
// package ID seeded in the vcs_templates table.
func productTypeToPackageID(pt backlog.ProductType) string {
	switch pt {
	case backlog.ProductTypeWeb, backlog.ProductTypeFullstack:
		return "nextjs-starter"
	case backlog.ProductTypeAPI:
		return "express-api"
	case backlog.ProductTypeMobile, backlog.ProductTypeIOS, backlog.ProductTypeAndroid:
		return "expo-react-native"
	default:
		return "" // no template for this type — skip repo init
	}
}

// priorityToInt maps backlog priority string to ticket priority int.
func priorityToInt(p backlog.Priority) int {
	switch p {
	case backlog.PriorityUrgent:
		return 4
	case backlog.PriorityHigh:
		return 3
	case backlog.PriorityMedium:
		return 2
	default:
		return 1
	}
}
