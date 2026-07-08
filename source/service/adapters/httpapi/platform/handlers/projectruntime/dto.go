package projectruntime

import "time"

type EnvDTO struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type EnvsResponse struct {
	Envs []EnvDTO `json:"envs"`
}

type UpsertEnvRequest struct {
	Value string `json:"value"`
}

type SecretDTO struct {
	Name      string     `json:"name"`
	Reference string     `json:"reference"`
	KeyID     string     `json:"key_id"`
	CreatedAt time.Time  `json:"created_at"`
	RotatedAt *time.Time `json:"rotated_at,omitempty"`
}

type SecretsResponse struct {
	Secrets []SecretDTO `json:"secrets"`
}

type UpsertSecretRequest struct {
	Reference string `json:"reference"`
	Value     string `json:"value"`
}

type UpsertSecretResponse struct {
	Name      string `json:"name"`
	Reference string `json:"reference"`
}

type McpServerDTO struct {
	Name          string            `json:"name"`
	URL           string            `json:"url"`
	Description   string            `json:"description"`
	Enabled       bool              `json:"enabled"`
	IsOrgScoped   bool              `json:"is_org_scoped"`
	IsAllProjects bool              `json:"is_all_projects"`
	Headers       map[string]string `json:"headers"`
	ProjectIDs    []string          `json:"project_ids"`
	Status        string            `json:"status"`
}

type McpServersResponse struct {
	Servers []McpServerDTO `json:"servers"`
}

type UpsertMcpServerRequest struct {
	URL           string            `json:"url"`
	Description   string            `json:"description"`
	Enabled       *bool             `json:"enabled"`
	IsOrgScoped   bool              `json:"is_org_scoped"`
	IsAllProjects bool              `json:"is_all_projects"`
	Headers       map[string]string `json:"headers"`
}

type UpsertMcpServerResponse struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	Enabled       bool   `json:"enabled"`
	IsOrgScoped   bool   `json:"is_org_scoped"`
	IsAllProjects bool   `json:"is_all_projects"`
}

type McpToolDTO struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type InspectMcpServerResponse struct {
	Reachable bool         `json:"reachable"`
	Status    string       `json:"status"`
	Tools     []McpToolDTO `json:"tools"`
	Error     string       `json:"error,omitempty"`
}

type StartMcpOAuthResponse struct {
	RedirectURL         string `json:"redirect_url"`
	AuthorizationServer string `json:"authorization_server"`
}

type CompleteMcpOAuthRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type CompleteMcpOAuthResponse struct {
	Status     string `json:"status"`
	ServerName string `json:"server_name"`
}

type DeclaredEnvDTO struct {
	Name       string   `json:"name"`
	Default    string   `json:"default,omitempty"`
	DeclaredBy []string `json:"declared_by"`
}

type DeclaredSecretDTO struct {
	Name       string   `json:"name"`
	Reference  string   `json:"reference"`
	DeclaredBy []string `json:"declared_by"`
}

type DeclaredRequirementsResponse struct {
	Envs              []DeclaredEnvDTO    `json:"envs"`
	Secrets           []DeclaredSecretDTO `json:"secrets"`
	ConfiguredEnvs    []string            `json:"configured_envs"`
	ConfiguredSecrets []string            `json:"configured_secrets"`
	MissingEnvs       []string            `json:"missing_envs"`
	MissingSecrets    []string            `json:"missing_secrets"`
}
