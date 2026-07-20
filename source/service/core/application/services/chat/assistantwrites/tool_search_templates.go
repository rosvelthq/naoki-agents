package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/ports/output"
)

const (
	searchTemplatesName   = "naoki_search_templates"
	templatesDefaultLimit = 10
	templatesMaxLimit     = 30
)

type searchTemplatesTool struct {
	toolBinding
}

func (t *searchTemplatesTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        searchTemplatesName,
		Description: "Search marketplace project templates. Optionally filter by a free-text query (matched against name/description) and/or stack tags. Returns the latest version of each template package with its template_id, which you pass to naoki_add_template_repo_to_project when adding another repo to an existing project. Full products are created with naoki_create_project_from_plan, which picks the best-fit template automatically. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"query": {Type: definition.SchemaString, Description: "Optional substring matched against template name and description."},
				"stacks": {
					Type:        definition.SchemaArray,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
					Description: "Optional stack keywords to match (e.g. \"next\", \"react\", \"go\").",
				},
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(templatesMaxLimit)),
					Default: float64(templatesDefaultLimit),
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *searchTemplatesTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Query  string   `json:"query"`
			Stacks []string `json:"stacks"`
			Limit  int      `json:"limit"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		limit := a.Limit
		if limit <= 0 {
			limit = templatesDefaultLimit
		}
		if limit > templatesMaxLimit {
			limit = templatesMaxLimit
		}
		// ListLatest takes a structured stacks filter; we fetch the latest set
		// and apply free-text/stack keyword filtering in-memory to keep the
		// tool forgiving about exact stack layer/key names.
		rows, _, err := t.svc.deps.Templates.ListLatest(ctx, nil, 0, templatesMaxLimit)
		if err != nil {
			return "", err
		}
		matched := filterTemplates(rows, a.Query, a.Stacks)
		if len(matched) > limit {
			matched = matched[:limit]
		}
		if len(matched) == 0 {
			return "No templates matched.", nil
		}
		return formatTemplates(matched), nil
	})
}

func (t *searchTemplatesTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Query string `json:"query"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return searchTemplatesName
	}
	if q := truncateHuman(a.Query); q != "" {
		return q
	}
	return searchTemplatesName
}

func filterTemplates(rows []template.Template, query string, stacks []string) []template.Template {
	q := strings.ToLower(strings.TrimSpace(query))
	keys := make([]string, 0, len(stacks))
	for _, s := range stacks {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			keys = append(keys, s)
		}
	}
	out := make([]template.Template, 0, len(rows))
	for _, tmpl := range rows {
		if q != "" {
			hay := strings.ToLower(tmpl.Name + " " + tmpl.Description)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		if len(keys) > 0 && !stacksContainAll(tmpl.Stacks, keys) {
			continue
		}
		out = append(out, tmpl)
	}
	return out
}

func stacksContainAll(s template.Stacks, keys []string) bool {
	flat := strings.ToLower(flattenStacks(s))
	for _, k := range keys {
		if !strings.Contains(flat, k) {
			return false
		}
	}
	return true
}

func flattenStacks(s template.Stacks) string {
	var parts []string
	for layer, kv := range s {
		for k, v := range kv {
			parts = append(parts, layer+":"+k+":"+v)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

func formatTemplates(rows []template.Template) string {
	var b strings.Builder
	for _, tmpl := range rows {
		fmt.Fprintf(&b, "template_id=%s package=%s v%d  %s\n", tmpl.ID, tmpl.PackageID, tmpl.Version, tmpl.Name)
		if tmpl.Description != "" {
			fmt.Fprintf(&b, "  %s\n", truncateHuman(tmpl.Description))
		}
		if flat := flattenStacks(tmpl.Stacks); flat != "" {
			fmt.Fprintf(&b, "  stacks: %s\n", flat)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
