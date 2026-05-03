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
