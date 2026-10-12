package llmmodelpolicy

import (
	"strings"

	"naokiagents/service/core/domain/appvars"
)

// CatalogModel is one row of the catalog an organization sees and edits.
type CatalogModel struct {
	ID             string
	Provider       string
	Model          string
	DisplayName    string
	Enabled        bool
	SupportsVision bool
}

type Catalog struct {
	// Customized is false until the organization saves its copy; until then
	// every platform model is enabled.
	Customized bool
	Models     []CatalogModel
	Defaults   map[Purpose]string
}

// CatalogID is the id a platform model has in an organization copy.
func CatalogID(m appvars.LLMModel) string {
	return strings.ToLower(strings.TrimSpace(m.Provider) + "/" + strings.TrimSpace(m.Model))
}

// CatalogIDs indexes the platform catalog for Validate.
func CatalogIDs(platform []appvars.LLMModel) map[string]bool {
	out := make(map[string]bool, len(platform))
	for _, m := range platform {
		out[CatalogID(m)] = true
	}
	return out
}

// BuildCatalog merges the organization copy over the live platform catalog.
// A model the platform published after the copy was saved starts disabled; a
// model the platform retired drops out.
func BuildCatalog(policy Policy, platform []appvars.LLMModel) Catalog {
	saved := make(map[string]Model, len(policy.Models))
	for _, m := range policy.Models {
		saved[strings.ToLower(strings.TrimSpace(m.ID))] = m
	}
	out := Catalog{Customized: policy.Configured(), Defaults: map[Purpose]string{}}
	live := map[string]bool{}
	for _, p := range platform {
		id := CatalogID(p)
		live[id] = true
		row := CatalogModel{ID: id, Provider: p.Provider, Model: p.Model, SupportsVision: p.SupportsVision, Enabled: !out.Customized}
		if m, ok := saved[id]; ok {
			row.DisplayName, row.Enabled = m.DisplayName, m.Enabled
		}
		out.Models = append(out.Models, row)
	}
	for purpose, model := range policy.Defaults {
		if live[strings.ToLower(strings.TrimSpace(model))] {
			out.Defaults[purpose] = model
		}
	}
	return out
}

// Normalize lowercases ids so defaults match their model rows exactly (the
// defaults table references the models table).
func (p Policy) Normalize() Policy {
	out := Policy{Defaults: map[Purpose]string{}}
	for _, m := range p.Models {
		m.ID = strings.ToLower(strings.TrimSpace(m.ID))
		m.DisplayName = strings.TrimSpace(m.DisplayName)
		out.Models = append(out.Models, m)
	}
	for purpose, model := range p.Defaults {
		if model = strings.ToLower(strings.TrimSpace(model)); model != "" {
			out.Defaults[purpose] = model
		}
	}
	return out
}
