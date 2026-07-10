package assistantplan

import (
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
)

type repositoryArg struct {
	Name         string `json:"name"`
	Role         string `json:"role"`
	Description  string `json:"description"`
	ProductType  string `json:"product_type"`
	TemplateHint string `json:"template_hint"`
}

func repositoriesSchema(description string) *definition.ToolSchema {
	return &definition.ToolSchema{
		Type:        definition.SchemaArray,
		Description: description,
		Items: &definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":          {Type: definition.SchemaString, Description: "Repository display name, e.g. Support Portal Web."},
				"role":          {Type: definition.SchemaString, Description: "Repository responsibility, e.g. customer and agent interface."},
				"description":   {Type: definition.SchemaString, Description: "What belongs in this repository and how it communicates with the others. If the project has multiple repos, make the repo boundary explicit and give each repo its own distinct naoki file port."},
				"product_type":  {Type: definition.SchemaString, Description: "web, api, mobile, ios, android, fullstack, or desktop."},
				"template_hint": {Type: definition.SchemaString, Description: "Template search hint such as next react frontend, express api, laravel php, or supabase. For multi-repo projects, use a different hint for each repo and keep the naoki file port distinct."},
			},
			Required:             []string{"name", "role", "description", "product_type"},
			AdditionalProperties: definition.Ptr(false),
		},
	}
}

func repositoryArgsToDomain(in []repositoryArg) []createbacklog.PlannedRepository {
	out := make([]createbacklog.PlannedRepository, 0, len(in))
	for _, repo := range in {
		name := strings.TrimSpace(repo.Name)
		role := strings.TrimSpace(repo.Role)
		description := strings.TrimSpace(repo.Description)
		productType := strings.TrimSpace(repo.ProductType)
		templateHint := strings.TrimSpace(repo.TemplateHint)
		if name == "" && role == "" && description == "" && productType == "" && templateHint == "" {
			continue
		}
		out = append(out, createbacklog.PlannedRepository{
			Name:         name,
			Role:         role,
			Description:  description,
			ProductType:  productType,
			TemplateHint: templateHint,
		})
	}
	return out
}
