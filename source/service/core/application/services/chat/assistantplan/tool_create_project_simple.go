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

const createProjectSimpleName = "naoki_create_project_simple"

const minClarificationsSimple = 1

type createProjectSimpleTool struct {
	toolBinding
}

func (t *createProjectSimpleTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: createProjectSimpleName,
		Description: fmt.Sprintf(
			"Simple mode only. Generate a product plan and immediately create a project from it with zero infrastructure decisions — the stack is always Supabase + Next.js (web) or Supabase + Expo (mobile); the AI picks the default template silently. Show the design style picker with naoki_choose_design_style_extended ONLY when the visual style is not already deducible from the request; if the user described a look (colors/minimal/etc.), skip the picker and pass the closest design_style directly. Then ask at most %d clarifying question if the idea is genuinely ambiguous (skip entirely when the intent is clear). Opens the build as one live interactive session (chat-as-ticket) and the UI redirects the user into it. Never call this in Advanced / Agent mode.",
			minClarificationsSimple,
		),
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Project name inferred from the user's idea."},
				"description": {Type: definition.SchemaString, Description: "What the product should do."},
				"product_type": {
					Type:        definition.SchemaString,
					Description: "One of web, mobile, ios, android, api, fullstack, desktop. Default web.",
					Enum:        []any{"web", "mobile", "ios", "android", "api", "fullstack", "desktop"},
				},
				"design_style": {
					Type:        definition.SchemaString,
					Description: "Visual style key from the extended picker (e.g. \"minimal\"). Leave empty if the user skipped the picker.",
				},
				"clarifications": {
					Type:        definition.SchemaArray,
					Description: "The at most 1 clarifying question you asked and the user's answer. Omit entirely when you asked none.",
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"question": {Type: definition.SchemaString},
							"answer":   {Type: definition.SchemaString},
						},
						Required:             []string{"question", "answer"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
				"mcp_server_names": {
					Type:        definition.SchemaArray,
					Description: "Names of MCP server connections the user connected for this product (via naoki_configure_mcp_server / naoki_connect_mcp_server). Each is linked to the new project so its agent and build ticket can use it. Omit when none were connected.",
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
			},
			Required:             []string{"name", "description"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createProjectSimpleTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	raw := call.Arguments
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	var a struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		ProductType    string `json:"product_type"`
		DesignStyle    string `json:"design_style"`
		Clarifications []struct {
			Question string `json:"question"`
			Answer   string `json:"answer"`
		} `json:"clarifications"`
		MCPServerNames []string `json:"mcp_server_names"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%v", err)}, nil
	}
	if a.Name == "" || a.Description == "" {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: `name` and `description` are required", createProjectSimpleName)}, nil
	}
	clarifications := make([]createbacklog.Clarification, 0, len(a.Clarifications))
	for _, c := range a.Clarifications {
		if strings.TrimSpace(c.Question) == "" || strings.TrimSpace(c.Answer) == "" {
			continue
		}
		clarifications = append(clarifications, createbacklog.Clarification{Question: c.Question, Answer: c.Answer})
	}
	gen, err := t.svc.generate.Execute(ctx, generatebacklog.Command{
		Name:        a.Name,
		Description: augmentDescription(a.Description, clarifications),
		ProductType: parseProductType(a.ProductType),
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	created, err := t.svc.create.Execute(ctx, createbacklog.Command{
		AccountID:          t.accountID,
		Name:               a.Name,
		Description:        a.Description,
		Backlog:            gen.Backlog,
		Clarifications:     clarifications,
		DesignStyle:        a.DesignStyle,
		UseDefaultTemplate: true,
		MCPServerNames:     a.MCPServerNames,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	summary := fmt.Sprintf(
		"Created project %s (%q) with tracker %s. Spun up expert agent %s (%q) and linked its build playbook %q plus specialized skills (%s)%s to it, then opened a live interactive session carrying the whole plan, assigned to that agent%s. Redirecting the user into the session to iterate live.",
		created.ProjectID, created.ProjectName, created.TrackerID,
		created.AgentID, created.AgentName,
		created.SkillName, formatSkillNames(created.SpecializedSkills), formatTechSkill(created.TechSkillName),
		formatLinkedMCPServers(created.MCPServersLinked),
	)
	return sessionRedirectOutput(created.ProjectID, created.TrackerID, created.TicketID, created.ProjectName, summary), nil
}

func (t *createProjectSimpleTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createProjectSimpleName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createProjectSimpleName
}
