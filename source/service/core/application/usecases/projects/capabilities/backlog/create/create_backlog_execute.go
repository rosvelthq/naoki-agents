package create

import (
	"context"
	"fmt"
	"strings"

	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/domain/ticket"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.Name) == "" {
		return Response{}, fmt.Errorf("name is required")
	}
	if strings.TrimSpace(cmd.OrganizationID) == "" {
		return Response{}, fmt.Errorf("organization_id is required")
	}

	// 1. Create the project (also creates the default ticket tracker).
	projectResp, err := uc.createProject.Execute(ctx, createproject.Command{
		OrganizationID: cmd.OrganizationID,
		Name:           cmd.Name,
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

	naokiAgentID := agent.FullstackAgentID
	todoStatus := string(ticket.StatusToDo)
	ticketsCreated := 0

	// 4. For each section: create a parent ticket (BACKLOG, no agent) then a child
	//    ticket per task (TODO, Naoki assigned) linked via CHILD_OF.
	var builtSections []backlog.BacklogSection
	for _, section := range cmd.Backlog.Sections {
		if len(section.Children) == 0 {
			continue
		}

		for _, task := range section.Children {
			priority := priorityToInt(task.Priority)
			_, err := uc.createTicket.Execute(ctx, createticket.Command{
				AccountID:       cmd.AccountID,
				OrganizationID:  cmd.OrganizationID,
				TrackerID:       tracker.ID,
				Name:            task.Title,
				Description:     buildTaskDescription(task, section, cmd.Backlog, cmd.Name, cmd.Description, builtSections),
				Priority:        &priority,
				AssignedAgentID: &naokiAgentID,
				Status:          &todoStatus,
			})
			if err != nil {
				return Response{}, fmt.Errorf("create task ticket %q: %w", task.Title, err)
			}
			ticketsCreated++
		}

		builtSections = append(builtSections, section)
	}

	// 5. Resolve template from product type and enqueue repo initialization (best-effort).
	// Tickets auto-start once the repo link is established by the worker.
	if uc.initializeRepo != nil && uc.templates != nil {
		packageID := productTypeToPackageID(cmd.Backlog.ProductType)
		tmpl, _ := uc.templates.GetLatestByPackageID(ctx, packageID)
		if tmpl != nil {
			_, _ = uc.initializeRepo.Execute(ctx, initializerepo.Command{
				UserID:         cmd.AccountID,
				OrganizationID: cmd.OrganizationID,
				ProjectID:      projectResp.ID,
				TemplateID:     tmpl.ID,
				Name:           cmd.Name,
				Description:    cmd.Description,
				Private:        true,
			})
		}
	}

	return Response{
		ProjectID:      projectResp.ID,
		ProjectName:    projectResp.Name,
		TrackerID:      tracker.ID,
		TicketsCreated: ticketsCreated,
	}, nil
}

// buildTaskDescription writes an actionable prompt for a child task ticket.
// It gives the agent: app context, what's already built, task-specific routes, and user stories.
func buildTaskDescription(
	task backlog.BacklogTask,
	section backlog.BacklogSection,
	b backlog.Backlog,
	appName string,
	appDescription string,
	builtSections []backlog.BacklogSection,
) string {
	var sb strings.Builder

	// App context — helps the agent understand what it's building.
	if appName != "" {
		sb.WriteString(fmt.Sprintf("We are building **%s**", appName))
		if appDescription != "" {
			sb.WriteString(fmt.Sprintf(" — %s", appDescription))
		}
		sb.WriteString(".\n\n")
	}

	sb.WriteString(fmt.Sprintf("Your task is to implement: **%s**\n\n", task.Title))

	sb.WriteString(fmt.Sprintf("**Module:** %s\n", section.Title))
	if task.Tech != "" {
		sb.WriteString(fmt.Sprintf("**Tech stack:** %s\n", task.Tech))
	}

	// What's already in place — so the agent doesn't rebuild prior work.
	if len(builtSections) > 0 {
		sb.WriteString("\n### Already implemented\n")
		for _, ps := range builtSections {
			sb.WriteString(fmt.Sprintf("- %s\n", ps.Title))
		}
	}

	// Routes relevant to this section.
	scopedRoutes := routesForSection(section.Title, b.Routes)
	if len(scopedRoutes) > 0 {
		sb.WriteString("\n### Routes\n")
		for _, r := range scopedRoutes {
			sb.WriteString(fmt.Sprintf("- `%s`\n", r))
		}
	}

	// User stories scoped to this section.
	scopedStories := storiesForSection(section.Title, b.Stories)
	if len(scopedStories) > 0 {
		sb.WriteString("\n### User stories\n")
		for _, s := range scopedStories {
			sb.WriteString(fmt.Sprintf("- %s\n", s))
		}
	}

	return strings.TrimSpace(sb.String())
}

// storiesForSection returns story descriptions whose section title overlaps with
// the backlog section title (case-insensitive keyword match). Returns nil when
// no match is found — callers must NOT fall back to all stories.
func storiesForSection(sectionTitle string, stories []backlog.StorySection) []string {
	lower := strings.ToLower(sectionTitle)
	var matched []string
	for _, ss := range stories {
		storyLower := strings.ToLower(ss.Title)
		if strings.Contains(storyLower, lower) || strings.Contains(lower, storyLower) {
			for _, si := range ss.Children {
				if si.Description != "" {
					matched = append(matched, si.Description)
				} else {
					matched = append(matched, si.Title)
				}
			}
		}
	}
	return matched
}

// routesForSection returns route titles that mention the section title (case-insensitive).
func routesForSection(sectionTitle string, routes []backlog.RouteSection) []string {
	lower := strings.ToLower(sectionTitle)
	var matched []string
	for _, rs := range routes {
		if strings.Contains(strings.ToLower(rs.Title), lower) {
			for _, ri := range rs.Children {
				matched = append(matched, ri.Title)
			}
		}
	}
	return matched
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
