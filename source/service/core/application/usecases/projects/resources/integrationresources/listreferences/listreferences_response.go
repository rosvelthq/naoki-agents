package listreferences

import "naokiagents/service/core/application/interfaces"

type Item struct {
	ResourceID       string `json:"resource_id"`
	ResourceSlug     string `json:"resource_slug"`
	Provider         string `json:"provider"`
	OutputKey        string `json:"output_key"`
	Sugar            string `json:"sugar"`
	Canonical        string `json:"canonical"`
	Label            string `json:"label"`
	RequiresScope    string `json:"requires_scope,omitempty"`
	AssignmentStatus string `json:"assignment_status"`
	Sensitive        bool   `json:"sensitive"`
}
type Response struct {
	interfaces.UseCaseBaseResponse
	References []Item
}
