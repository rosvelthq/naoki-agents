package assistantplan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/core/ports/output"
)

const createProjectFromPlanName = "naoki_create_project_from_plan"

const minClarifications = 3

type createProjectFromPlanTool struct {
	toolBinding
}

func (t *createProjectFromPlanTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createProjectFromPlanName,
		Description: fmt.Sprintf("Generate a product plan (backlog, user stories, routes) and create a real project from it. This persists data. Use this only when the user explicitly asks to create/build the project now, or after the user has approved a presented plan and asks to proceed. Never use this when the user asked to make, define, show, review, or deliver a plan first; in that case use naoki_plan_backlog and stop. In order, this: finds the best-fitting template for each planned repository and creates the repository or repositories first, creates a project-specific expert agent, mints a build playbook plus specialized requirements/product/design/data/testing skills from the plan and answers and links them to that agent, then opens a single TO_DO ticket carrying the whole plan, assigned to the agent. Before calling this you MUST clear up ambiguities by asking the user at least %d key clarifying questions, one at a time, with naoki_ask_user (kind=\"choice\", allow_custom=true so they can pick an option or write their own). Do not use a fixed questionnaire. Prefer exactly %d high-signal questions unless the user asks for deeper planning or the idea is materially ambiguous. Keep questions user-friendly: ask where people will use the product, who uses it, workflow, look and feel, integrations, auth, data, or launch acceptance criteria before technical implementation. Capture usage surface/device because it drives product_type and the starter template, but use non-technical labels such as browser, phone, desktop, backend/API, other systems/API, or not sure. Never ask how or where to deploy infrastructure; Naoki cannot provision cloud, VPS, serverless, Kubernetes, or production deploys. For backend/API products, ask one runtime/framework preference only if it changes the template choice: Laravel/PHP, Express/Node, Supabase-first, or other/no preference. Then ask only the few answers that materially change architecture, business logic, UX/design, data, integrations, testing, or release scope. For UI products include one UX/design decision unless already clear; for API/backend products include one backend runtime/framework, data, auth, or integration decision if needed. Pass every question and the user's answer back in `clarifications`.", minClarifications, minClarifications),
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Project name."},
				"description": {Type: definition.SchemaString, Description: "What the product/feature should do, in at most 1000 characters (~150 words). HARD LIMIT: this text and the clarifications below are concatenated into one field capped at 2000 characters, and going over makes the call fail outright. Write the product intent densely: target user, core job, must-have v1 outcome, explicit non-goals. Do not restate the conversation and do not repeat the clarifications here."},
				"product_type": {
					Type:        definition.SchemaString,
					Description: "One of web, mobile, ios, android, api, fullstack, desktop. Defaults to web.",
					Enum:        []any{"web", "mobile", "ios", "android", "api", "fullstack", "desktop"},
				},
				"clarifications": {
					Type:        definition.SchemaArray,
					Description: fmt.Sprintf("The at least %d adaptive, user-friendly clarifying questions you asked via naoki_ask_user and the user's answers. Required -- do not invent answers; gather them from the user first. Keep each question plus its answer under 150 characters: summarize what the user chose, never paste their full message. These count against the same 2000-character budget as `description`.", minClarifications),
					MinItems:    definition.Ptr(minClarifications),
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"question": {Type: definition.SchemaString, Description: "The clarifying question you asked."},
							"answer":   {Type: definition.SchemaString, Description: "The user's answer (their selected option or free-form text)."},
						},
						Required:             []string{"question", "answer"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
				"design_style": {
					Type:        definition.SchemaString,
					Description: "Optional visual style key for UI products (e.g. \"minimal\", \"neobrutalism\"). Only set this if the user already told you the style in chat; otherwise leave it empty and let the design-style picker canvas capture it. Empty or unknown falls back to the default style.",
				},
				"repositories": repositoriesSchema("Optional repository plan when the user explicitly asks for multiple repositories in one project. Include one item per repository so project creation initializes them. For frontend/backend splits, include both repos with communication responsibilities."),
				"mcp_server_names": {
					Type:        definition.SchemaArray,
					Description: "Names of MCP server connections the user connected for this product (via naoki_configure_mcp_server / naoki_connect_mcp_server). Each is linked to the new project so its expert agent and ticket loop can use it. Omit when none were connected.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
			},
			Required:             []string{"name", "description", "clarifications"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createProjectFromPlanTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name           string `json:"name"`
			Description    string `json:"description"`
			ProductType    string `json:"product_type"`
			DesignStyle    string `json:"design_style"`
			Clarifications []struct {
				Question string `json:"question"`
				Answer   string `json:"answer"`
			} `json:"clarifications"`
			Repositories   []repositoryArg `json:"repositories"`
			MCPServerNames []string        `json:"mcp_server_names"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.Description == "" {
			return toolFeedback("%s: `name` and `description` are required", createProjectFromPlanName)
		}
		clarifications := make([]createbacklog.Clarification, 0, len(a.Clarifications))
		for _, c := range a.Clarifications {
			if strings.TrimSpace(c.Question) == "" || strings.TrimSpace(c.Answer) == "" {
				continue
			}
			clarifications = append(clarifications, createbacklog.Clarification{Question: c.Question, Answer: c.Answer})
		}
		if len(clarifications) < minClarifications {
			return toolFeedback(
				"%s: ask the user at least %d clarifying questions first (use naoki_ask_user, kind=\"choice\", allow_custom=true, one at a time), then call this again with their answers in `clarifications`. Got %d.",
				createProjectFromPlanName, minClarifications, len(clarifications),
			)
		}
		gen, err := t.svc.generate.Execute(ctx, generatebacklog.Command{
			Name:        a.Name,
			Description: augmentDescription(a.Description, clarifications),
			ProductType: parseProductType(a.ProductType),
		})
		if err != nil {
			return "", err
		}
		created, err := t.svc.create.Execute(ctx, createbacklog.Command{
			AccountID:      t.accountID,
			Name:           a.Name,
			Description:    a.Description,
			Backlog:        gen.Backlog,
			Clarifications: clarifications,
			DesignStyle:    a.DesignStyle,
			Repositories:   plannedRepositoriesFromInputs(a.Name, a.Description, clarifications, repositoryArgsToDomain(a.Repositories)),
			MCPServerNames: a.MCPServerNames,
		})
		if err != nil {
			return "", err
		}
		repoSummary := "no repository initialization was configured"
		if len(created.RepositoriesInitialized) > 0 {
			repoSummary = fmt.Sprintf("queued %d repository initialization(s): %s", len(created.RepositoriesInitialized), formatRepositoryInitializations(created.RepositoriesInitialized))
		}
		return fmt.Sprintf(
			"Created project %s (%q) with tracker %s from the plan, %s. Spun up expert agent %s (%q), minted skill %s (%q), linked specialized skills %s to the agent%s, and opened a single TO_DO ticket carrying the whole plan, assigned to that agent.",
			created.ProjectID, created.ProjectName, created.TrackerID, repoSummary, created.AgentID, created.AgentName, created.SkillID, created.SkillName, formatSkillNames(created.SpecializedSkills), formatLinkedMCPServers(created.MCPServersLinked),
		), nil
	})
}

func (t *createProjectFromPlanTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createProjectFromPlanName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createProjectFromPlanName
}

func formatRepositoryInitializations(repos []createbacklog.RepositoryInitializationRef) string {
	if len(repos) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(repos))
	for _, repo := range repos {
		name := strings.TrimSpace(repo.Name)
		if name == "" {
			name = "repository"
		}
		if repo.JobID != "" {
			parts = append(parts, fmt.Sprintf("%s (job %s)", name, repo.JobID))
			continue
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ", ")
}
