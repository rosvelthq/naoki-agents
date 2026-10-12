package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmcredential"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Provider       llmcredential.Provider
	Label          string
	APIKey         string
	BaseURL        string
	Models         []string
	AccountID      string
	OrganizationID string
}
