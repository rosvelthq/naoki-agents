package supabase

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	repository output.SupabaseIntegrationRepository
	client     output.SupabaseManagementClient
	secretKey  string
	keyID      string
}

var _ interfaces.SupabaseIntegrationService = (*service)(nil)

func NewService(repository output.SupabaseIntegrationRepository, client output.SupabaseManagementClient, secretKey string, keyIDs ...string) (interfaces.SupabaseIntegrationService, error) {
	if repository == nil || client == nil {
		return nil, errors.New("supabase integration repository and client are required")
	}
	if secretKey == "" {
		return nil, errors.New("supabase integration secret key is required")
	}
	keyID := "v1"
	if len(keyIDs) > 0 && keyIDs[0] != "" {
		keyID = keyIDs[0]
	}
	return &service{repository: repository, client: client, secretKey: secretKey, keyID: keyID}, nil
}
