package assistantstatus

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const (
	statusName = "naoki_status"
	scopeMe    = "me"
	scopeTeam  = "team"
	// defaultWindow is "since yesterday" when the person names no moment.
	defaultWindow = 24 * time.Hour
	// maxWindow bounds how far back one read goes.
	maxWindow = 90 * 24 * time.Hour
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type statusTool struct {
	svc       *service
	accountID string
	orgID     string
}

func (t *statusTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: statusName,
		Description: "Where work stands in the organization: the tickets and sessions that moved since a moment (default: the last 24 hours), " +
			"newest first, each with its project, status, latest summary and what is pending, whether it is waiting for the user's answer, " +
			"and whether it is ready for review. Use it for any question about status, progress or what happened. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"scope": {
					Type:        definition.SchemaString,
					Enum:        []any{scopeMe, scopeTeam},
					Default:     scopeMe,
					Description: `"me": the user's own work (assigned to them, opened by them, or where they wrote). "team": everyone's, grouped by person.`,
				},
				"since": {
					Type:        definition.SchemaString,
					Description: "Optional ISO 8601 date or date-time (e.g. 2026-10-06 or 2026-10-06T09:00:00Z). Default: 24 hours ago.",
				},
				"projectId": {Type: definition.SchemaString, Description: "Optional project UUID to look at one project only."},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

type statusArgs struct {
	Scope     string `json:"scope"`
	Since     string `json:"since"`
	ProjectID string `json:"projectId"`
}

func (t *statusTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a statusArgs
	raw := call.Arguments
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return feedback("invalid arguments: %v", err), nil
	}
	scope := strings.ToLower(strings.TrimSpace(a.Scope))
	if scope == "" {
		scope = scopeMe
	}
	if scope != scopeMe && scope != scopeTeam {
		return feedback(`scope must be "me" or "team"`), nil
	}
	projectID := strings.TrimSpace(a.ProjectID)
	if projectID != "" && !uuidPattern.MatchString(projectID) {
		return feedback("projectId must be a project UUID"), nil
	}
	now := t.svc.now().UTC()
	since, note, err := resolveSince(a.Since, now)
	if err != nil {
		return feedback("%v", err), nil
	}
	report, err := t.svc.report(ctx, request{
		accountID: t.accountID, orgID: t.orgID, scope: scope, since: since, projectID: projectID, now: now, note: note,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return agentloopsvc.ToolOutput{Content: naokihost.TruncateOutput(report)}, nil
}

func (t *statusTool) ToHumanString(call output.LLMToolCall) string {
	var a statusArgs
	if err := json.Unmarshal(call.Arguments, &a); err == nil && strings.EqualFold(strings.TrimSpace(a.Scope), scopeTeam) {
		return "Team status"
	}
	return "Your status"
}

func feedback(format string, args ...any) agentloopsvc.ToolOutput {
	return agentloopsvc.ToolOutput{Content: statusName + ": " + fmt.Sprintf(format, args...)}
}

var sinceLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", time.DateOnly}

// resolveSince parses the moment the person named (UTC when it carries no
// zone), defaulting to 24 hours ago. A moment in the future is refused; one
// older than maxWindow is clamped, and the note says so.
func resolveSince(raw string, now time.Time) (time.Time, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return now.Add(-defaultWindow), "", nil
	}
	for _, layout := range sinceLayouts {
		at, err := time.Parse(layout, raw)
		if err != nil {
			continue
		}
		at = at.UTC()
		if at.After(now) {
			return time.Time{}, "", fmt.Errorf("since %q is in the future", raw)
		}
		if oldest := now.Add(-maxWindow); at.Before(oldest) {
			return oldest, "since was clamped to 90 days ago", nil
		}
		return at, "", nil
	}
	return time.Time{}, "", fmt.Errorf("since %q is not an ISO 8601 date or date-time", raw)
}
