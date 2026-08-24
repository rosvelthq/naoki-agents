package assistantplan

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/core/ports/output"
)

const planBacklogName = "naoki_plan_backlog"

type planBacklogTool struct {
	toolBinding
}

func (t *planBacklogTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        planBacklogName,
		Description: fmt.Sprintf("Generate a product plan from an idea: a backlog of tasks grouped by area, user stories, and app routes/screens. Use this when the user asks to make, define, show, review, or deliver a plan; asks to do research/connection/design first and then plan; or says to plan before building. This only produces the plan for review (it opens an editable canvas) -- it does not create anything. Before calling this you MUST clear up ambiguities by asking the user at least %d key clarifying questions, one at a time, with naoki_ask_user (kind=\"choice\", allow_custom=true so they can pick an option or write their own). Do not use a fixed questionnaire. Prefer exactly %d high-signal questions unless the user asks for deeper planning or the idea is materially ambiguous. Keep questions user-friendly: ask where people will use the product, who uses it, workflow, look and feel, integrations, auth, data, or launch acceptance criteria before technical implementation. Capture usage surface/device because it drives product_type and the starter template, but use non-technical labels such as browser, phone, desktop, backend/API, other systems/API, or not sure. Never ask how or where to deploy infrastructure; Naoki cannot provision cloud, VPS, serverless, Kubernetes, or production deploys. For backend/API products, ask one runtime/framework preference only if it changes the template choice: Laravel/PHP, Express/Node, Supabase-first, or other/no preference. Then ask only the few answers that materially change architecture, business logic, UX/design, data, integrations, testing, or release scope. For UI products include one UX/design decision unless already clear; for API/backend products include one backend runtime/framework, data, auth, or integration decision if needed. Pass every question and the user's answer back in `clarifications` so the plan and generated skills reflect them.", minClarifications, minClarifications),
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Short product/feature name."},
				"description": {Type: definition.SchemaString, Description: "What the product/feature should do, in at most 1000 characters (~150 words). HARD LIMIT: this text and the clarifications below are concatenated into one field capped at 2000 characters, and going over makes the call fail outright — you do not get a partial plan. Write the product intent densely: target user, core job, must-have v1 outcome, explicit non-goals. Do not restate the conversation, do not repeat the clarifications here, and do not pad for thoroughness — the planner reads intent, not transcript."},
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
				"repositories": repositoriesSchema("Optional repository plan when the user explicitly asks for multiple repositories in one project. Include one item per repository so the plan canvas shows them and project creation initializes them. For frontend/backend splits, include both repos with communication responsibilities."),
			},
			Required:             []string{"name", "description", "clarifications"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *planBacklogTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		ProductType    string `json:"product_type"`
		Clarifications []struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		} `json:"clarifications"`
		Repositories []repositoryArg `json:"repositories"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%v", err)}, nil
	}
	if a.Name == "" || a.Description == "" {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: `name` and `description` are required", planBacklogName)}, nil
	}
	clarifications := make([]createbacklog.Clarification, 0, len(a.Clarifications))
	for _, c := range a.Clarifications {
		if strings.TrimSpace(c.Question) == "" || strings.TrimSpace(c.Answer) == "" {
			continue
		}
		clarifications = append(clarifications, createbacklog.Clarification{Question: c.Question, Answer: c.Answer})
	}
	if len(clarifications) < minClarifications {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf(
			"%s: ask the user at least %d clarifying questions first (use naoki_ask_user, kind=\"choice\", allow_custom=true, one at a time), then call this again with their answers in `clarifications`. Got %d.",
			planBacklogName, minClarifications, len(clarifications),
		)}, nil
	}
	resp, err := t.svc.generate.Execute(ctx, generatebacklog.Command{
		Name:        a.Name,
		Description: augmentDescription(a.Description, clarifications),
		ProductType: parseProductType(a.ProductType),
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	repositories := plannedRepositoriesFromInputs(a.Name, a.Description, clarifications, repositoryArgsToDomain(a.Repositories))
	card, err := backlogCard(a.Name, a.Description, resp.Backlog, clarifications, repositories)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	// Hand the turn back so the user can review and edit the plan on the canvas;
	// the workbench renders the editable canvas from this tool result and creates
	// the project from the edited backlog when the user confirms.
	return agentloopsvc.ToolOutput{
		Content:    card,
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *planBacklogTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return planBacklogName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return planBacklogName
}
