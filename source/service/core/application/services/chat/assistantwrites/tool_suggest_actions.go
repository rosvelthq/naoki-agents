package assistantwrites

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainuuid "naokiagents/service/core/domain/uuid"
	"naokiagents/service/core/ports/output"
)

const suggestActionsName = "naoki_suggest_actions"

// Card contract (`action_buttons`). The API never names client routes or URLs:
// a navigate action points at a semantic destination (`target.kind` plus domain
// ids) and the client maps it to its own page, hiding what it does not know. A
// draft_message action only fills the user's composer; it never sends.
const (
	actionButtonsCard = "action_buttons"

	actionKindNavigate     = "navigate"
	actionKindDraftMessage = "draft_message"

	maxSuggestedActions  = 4
	maxActionLabelRunes  = 40
	maxDraftTextRunes    = 500
	maxSessionDraftRunes = 4000
)

// Navigate target kinds. Ids are verified against the caller's organization
// before the card is emitted; the stored card also carries the resolved display
// names so the client can label the page without another lookup.
const (
	targetProject         = "project"
	targetProjectSettings = "project_settings"
	targetTicket          = "ticket"
	targetSession         = "session"
	targetMCPServers      = "mcp_servers"
	targetGitHubSettings  = "github_settings"
	targetSettings        = "settings"
)

var (
	navigateTargetKinds = []string{
		targetProject, targetProjectSettings, targetTicket, targetSession,
		targetMCPServers, targetGitHubSettings, targetSettings,
	}
	// Tab ids are the client's own (project settings page and SettingsTab).
	projectSettingsTabs = []string{"general", "environment", "repositories", "mcp"}
	settingsTabs        = []string{"general", "profile", "organization", "billing", "members", "github", "slack", "supabase"}
	ticketViews         = []string{"ticket", "preview", "config"}
)

// suggestActionsTool shows a few buttons under the assistant's reply: open a
// page of the app, or put a suggested reply in the composer.
type suggestActionsTool struct {
	toolBinding
}

func enumOf(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func (t *suggestActionsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: suggestActionsName,
		Description: "Show up to 4 buttons under your reply. Two kinds only: " +
			"\"navigate\" opens a page of the app (a project, its settings, a ticket, a session, MCP connections, GitHub, or settings) " +
			"named by target.kind plus the ids you already have from other tools — never a URL; " +
			"\"draft_message\" puts a suggested reply in the user's composer for them to edit and send (it is never sent for them). " +
			"Use it after creating or finding something the user will want to open. Ids must exist in this organization.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"actions": {
					Type:        definition.SchemaArray,
					Description: "1 to 4 buttons, most useful first.",
					MinItems:    definition.Ptr(1),
					MaxItems:    definition.Ptr(maxSuggestedActions),
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"label": {
								Type:        definition.SchemaString,
								MaxLength:   definition.Ptr(maxActionLabelRunes),
								Description: "Short button text, e.g. \"Open project\" or \"Environment settings\".",
							},
							"kind": {
								Type:        definition.SchemaString,
								Enum:        enumOf([]string{actionKindNavigate, actionKindDraftMessage}),
								Description: "navigate (open a page) or draft_message (fill the composer).",
							},
							"target": {
								Type: definition.SchemaObject,
								Description: "For navigate. kind=project needs project_id; project_settings needs project_id and takes an optional tab; " +
									"ticket needs ticket_id and takes an optional view; session needs ticket_id (the ticket the session runs on); " +
									"mcp_servers and github_settings take nothing; settings takes an optional tab.",
								Properties: map[string]*definition.ToolSchema{
									"kind": {
										Type: definition.SchemaString,
										Enum: enumOf(navigateTargetKinds),
									},
									"project_id": {Type: definition.SchemaString, Description: "Project UUID."},
									"ticket_id":  {Type: definition.SchemaString, Description: "Ticket UUID."},
									"tab": {
										Type: definition.SchemaString,
										Description: "project_settings: " + strings.Join(projectSettingsTabs, ", ") +
											". settings: " + strings.Join(settingsTabs, ", ") + ".",
									},
									"view": {
										Type:        definition.SchemaString,
										Enum:        enumOf(ticketViews),
										Description: "ticket only: which pane opens.",
									},
								},
								Required:             []string{"kind"},
								AdditionalProperties: definition.Ptr(false),
							},
							"text": {
								Type:        definition.SchemaString,
								MaxLength:   definition.Ptr(maxDraftTextRunes),
								Description: "For draft_message: the text placed in the composer.",
							},
							"draft": {
								Type:        definition.SchemaString,
								MaxLength:   definition.Ptr(maxSessionDraftRunes),
								Description: "For navigate to a session only: text placed in that session's composer.",
							},
						},
						Required:             []string{"label", "kind"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
			},
			Required:             []string{"actions"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

type suggestActionsArgs struct {
	Actions []suggestedAction `json:"actions"`
}

type suggestedAction struct {
	Label  string           `json:"label"`
	Kind   string           `json:"kind"`
	Target *suggestedTarget `json:"target"`
	Text   string           `json:"text"`
	Draft  string           `json:"draft"`
}

type suggestedTarget struct {
	Kind      string `json:"kind"`
	ProjectID string `json:"project_id"`
	TicketID  string `json:"ticket_id"`
	Tab       string `json:"tab"`
	View      string `json:"view"`
}

// actionButton is one validated button of the emitted card.
type actionButton struct {
	Label  string        `json:"label"`
	Kind   string        `json:"kind"`
	Target *actionTarget `json:"target,omitempty"`
	Text   string        `json:"text,omitempty"`
	Draft  string        `json:"draft,omitempty"`
}

// actionTarget is the semantic destination as the client receives it: ids the
// server verified plus their display names, never a path or URL.
type actionTarget struct {
	Kind        string `json:"kind"`
	ProjectID   string `json:"projectId,omitempty"`
	ProjectName string `json:"projectName,omitempty"`
	TicketID    string `json:"ticketId,omitempty"`
	TicketTitle string `json:"ticketTitle,omitempty"`
	Tab         string `json:"tab,omitempty"`
	View        string `json:"view,omitempty"`
}

type actionButtonsPayload struct {
	Card    string         `json:"card"`
	Message string         `json:"message,omitempty"`
	Actions []actionButton `json:"actions"`
}

func (t *suggestActionsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a suggestActionsArgs
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			return toolFeedback("%s: invalid arguments: %v. Only label, kind, target, text and draft are accepted; there is no url field.", suggestActionsName, err)
		}
		if len(a.Actions) == 0 {
			return toolFeedback("%s: at least one action is required.", suggestActionsName)
		}
		if len(a.Actions) > maxSuggestedActions {
			return toolFeedback("%s: at most %d actions; keep the most useful ones.", suggestActionsName, maxSuggestedActions)
		}

		buttons := make([]actionButton, 0, len(a.Actions))
		for i, act := range a.Actions {
			btn, msg, err := t.validateAction(ctx, act)
			if err != nil {
				return "", err
			}
			if msg != "" {
				return toolFeedback("%s: action %d: %s", suggestActionsName, i+1, msg)
			}
			buttons = append(buttons, btn)
		}

		out, err := json.Marshal(actionButtonsPayload{Card: actionButtonsCard, Actions: buttons})
		if err != nil {
			return "", err
		}
		// Not an abort: the assistant can keep talking after the buttons.
		return string(out), nil
	})
}

// validateAction rebuilds one button from validated fields only. A non-empty
// msg is a correctable problem for the model; err is an infrastructure failure.
func (t *suggestActionsTool) validateAction(ctx context.Context, act suggestedAction) (actionButton, string, error) {
	label, msg := cleanLabel(act.Label)
	if msg != "" {
		return actionButton{}, msg, nil
	}
	switch act.Kind {
	case actionKindNavigate:
		if strings.TrimSpace(act.Text) != "" {
			return actionButton{}, "navigate takes a target, not text.", nil
		}
		if act.Target == nil {
			return actionButton{}, "navigate requires a target.", nil
		}
		target, msg, err := t.resolveTarget(ctx, *act.Target)
		if err != nil || msg != "" {
			return actionButton{}, msg, err
		}
		draft := strings.TrimSpace(act.Draft)
		if draft != "" && target.Kind != targetSession {
			return actionButton{}, "draft is only valid when navigating to a session.", nil
		}
		if utf8.RuneCountInString(draft) > maxSessionDraftRunes {
			return actionButton{}, fmt.Sprintf("session draft is longer than %d characters.", maxSessionDraftRunes), nil
		}
		return actionButton{Label: label, Kind: actionKindNavigate, Target: &target, Draft: draft}, "", nil
	case actionKindDraftMessage:
		if act.Target != nil {
			return actionButton{}, "draft_message takes text, not a target.", nil
		}
		if strings.TrimSpace(act.Draft) != "" {
			return actionButton{}, "draft_message takes text, not a session draft.", nil
		}
		text := strings.TrimSpace(act.Text)
		if text == "" {
			return actionButton{}, "draft_message requires text.", nil
		}
		if utf8.RuneCountInString(text) > maxDraftTextRunes {
			return actionButton{}, fmt.Sprintf("draft_message text is longer than %d characters.", maxDraftTextRunes), nil
		}
		return actionButton{Label: label, Kind: actionKindDraftMessage, Text: text}, "", nil
	default:
		return actionButton{}, fmt.Sprintf("invalid kind %q: use %q or %q (links to URLs and sending messages for the user are not allowed).",
			act.Kind, actionKindNavigate, actionKindDraftMessage), nil
	}
}

func cleanLabel(raw string) (string, string) {
	label := strings.TrimSpace(raw)
	if label == "" {
		return "", "label is required."
	}
	if utf8.RuneCountInString(label) > maxActionLabelRunes {
		return "", fmt.Sprintf("label %q is longer than %d characters.", label, maxActionLabelRunes)
	}
	if strings.IndexFunc(label, unicode.IsControl) >= 0 {
		return "", "label must be a single line of plain text."
	}
	return label, ""
}

// resolveTarget checks the target shape and that every id belongs to the
// caller's organization (the repositories are organization-scoped: a foreign
// id reads as missing).
func (t *suggestActionsTool) resolveTarget(ctx context.Context, in suggestedTarget) (actionTarget, string, error) {
	kind := strings.TrimSpace(in.Kind)
	projectID := strings.TrimSpace(in.ProjectID)
	ticketID := strings.TrimSpace(in.TicketID)
	tab := strings.TrimSpace(in.Tab)
	view := strings.TrimSpace(in.View)

	allowed := map[string]bool{}
	switch kind {
	case targetProject:
		allowed["project_id"] = true
	case targetProjectSettings:
		allowed["project_id"], allowed["tab"] = true, true
	case targetTicket:
		allowed["ticket_id"], allowed["view"] = true, true
	case targetSession:
		allowed["ticket_id"] = true
	case targetSettings:
		allowed["tab"] = true
	case targetMCPServers, targetGitHubSettings:
	default:
		return actionTarget{}, fmt.Sprintf("invalid target.kind %q: use one of %s.", kind, strings.Join(navigateTargetKinds, ", ")), nil
	}
	for field, value := range map[string]string{"project_id": projectID, "ticket_id": ticketID, "tab": tab, "view": view} {
		if value != "" && !allowed[field] {
			return actionTarget{}, fmt.Sprintf("target.kind %q does not take %s.", kind, field), nil
		}
	}

	out := actionTarget{Kind: kind}
	switch kind {
	case targetProject, targetProjectSettings:
		if kind == targetProjectSettings && tab != "" && !slices.Contains(projectSettingsTabs, tab) {
			return actionTarget{}, fmt.Sprintf("invalid project_settings tab %q: use one of %s.", tab, strings.Join(projectSettingsTabs, ", ")), nil
		}
		name, msg, err := t.projectName(ctx, projectID)
		if err != nil || msg != "" {
			return actionTarget{}, msg, err
		}
		out.ProjectID, out.ProjectName, out.Tab = projectID, name, tab
	case targetTicket, targetSession:
		if view != "" && !slices.Contains(ticketViews, view) {
			return actionTarget{}, fmt.Sprintf("invalid ticket view %q: use one of %s.", view, strings.Join(ticketViews, ", ")), nil
		}
		res, msg, err := t.ticketTarget(ctx, ticketID)
		if err != nil || msg != "" {
			return actionTarget{}, msg, err
		}
		res.Kind, res.View = kind, view
		out = res
	case targetSettings:
		if tab != "" && !slices.Contains(settingsTabs, tab) {
			return actionTarget{}, fmt.Sprintf("invalid settings tab %q: use one of %s.", tab, strings.Join(settingsTabs, ", ")), nil
		}
		out.Tab = tab
	}
	return out, "", nil
}

func (t *suggestActionsTool) projectName(ctx context.Context, projectID string) (string, string, error) {
	if projectID == "" {
		return "", "target requires project_id.", nil
	}
	if !domainuuid.IsValid(projectID) {
		return "", fmt.Sprintf("project_id %q is not a project id; use the id returned by naoki_list_projects.", projectID), nil
	}
	if t.svc.deps.Projects == nil {
		return "", "project links are not available here; use another action.", nil
	}
	p, err := t.svc.deps.Projects.GetByID(ctx, projectID)
	if err != nil {
		return "", "", fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return "", fmt.Sprintf("project %s was not found in this organization.", projectID), nil
	}
	return p.Name, "", nil
}

func (t *suggestActionsTool) ticketTarget(ctx context.Context, ticketID string) (actionTarget, string, error) {
	if ticketID == "" {
		return actionTarget{}, "target requires ticket_id.", nil
	}
	if !domainuuid.IsValid(ticketID) {
		return actionTarget{}, fmt.Sprintf("ticket_id %q is not a ticket id.", ticketID), nil
	}
	deps := t.svc.deps
	if deps.Tickets == nil {
		return actionTarget{}, "ticket links are not available here; use another action.", nil
	}
	tk, err := deps.Tickets.GetByID(ctx, ticketID)
	if err != nil {
		return actionTarget{}, "", fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return actionTarget{}, fmt.Sprintf("ticket %s was not found in this organization.", ticketID), nil
	}
	out := actionTarget{TicketID: tk.ID, TicketTitle: tk.Name}
	// The project only labels the page; a ticket without one still opens.
	tracker, err := deps.Trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return actionTarget{}, "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker != nil && tracker.ProjectID != "" && deps.Projects != nil {
		p, err := deps.Projects.GetByID(ctx, tracker.ProjectID)
		if err != nil {
			return actionTarget{}, "", fmt.Errorf("get project: %w", err)
		}
		if p != nil {
			out.ProjectID, out.ProjectName = p.ID, p.Name
		}
	}
	return out, "", nil
}

func (t *suggestActionsTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Actions []struct {
			Label string `json:"label"`
		} `json:"actions"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil || len(a.Actions) == 0 {
		return "Suggest actions"
	}
	if label := truncateHuman(a.Actions[0].Label); label != "" {
		return label
	}
	return "Suggest actions"
}
