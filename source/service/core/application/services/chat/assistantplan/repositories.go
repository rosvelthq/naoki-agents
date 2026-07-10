package assistantplan

import (
	"fmt"
	"strings"

	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
)

func plannedRepositoriesFromInputs(name, description string, clarifications []createbacklog.Clarification, explicit []createbacklog.PlannedRepository) []createbacklog.PlannedRepository {
	if len(explicit) > 0 {
		return explicit
	}
	var text strings.Builder
	text.WriteString(description)
	for _, c := range clarifications {
		text.WriteString(" ")
		text.WriteString(c.Question)
		text.WriteString(" ")
		text.WriteString(c.Answer)
	}
	if !requestsMultiRepo(text.String()) {
		return nil
	}
	base := strings.TrimSpace(name)
	if base == "" {
		base = "Product"
	}
	return []createbacklog.PlannedRepository{
		{
			Name:         fmt.Sprintf("%s Web", base),
			Role:         "customer and agent interface",
			Description:  "Frontend interface used by customers, agents, and administrators. It consumes the server API for tickets, comments, attachments, search, filters, and metrics. Give this repository its own distinct naoki file port.",
			ProductType:  "web",
			TemplateHint: "frontend web client UI React Next.js Supabase",
		},
		{
			Name:         fmt.Sprintf("%s Server", base),
			Role:         "server logic, storage, authentication, and integrations",
			Description:  "Backend API and data layer for ticket lifecycle, assignments, priorities, statuses, comments, customer replies, attachments, permissions, metrics, authentication, storage, and integrations. Give this repository its own distinct naoki file port.",
			ProductType:  "api",
			TemplateHint: "backend api server Express Node Supabase auth storage integrations",
		},
	}
}

func requestsMultiRepo(s string) bool {
	s = strings.ToLower(s)
	if !(strings.Contains(s, "repo") || strings.Contains(s, "repositorio")) {
		return false
	}
	if containsAnyText(s, "two repo", "2 repo", "dos repo", "multiple repo", "múltiples repo", "separate repo", "independent repo", "repositorios independientes") {
		return true
	}
	return containsAnyText(s, "frontend", "front-end", "interface", "interfaz", "client") &&
		containsAnyText(s, "backend", "back-end", "server", "servidor", "api")
}

func containsAnyText(s string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}
