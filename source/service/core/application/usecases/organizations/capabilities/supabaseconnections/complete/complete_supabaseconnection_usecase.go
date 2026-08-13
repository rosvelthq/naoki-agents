package complete

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repository  output.SupabaseIntegrationRepository
	client      output.SupabaseManagementClient
	redirectURI string
	secretKey   string
	keyID       string
	now         func() time.Time
}

func NewUseCase(repository output.SupabaseIntegrationRepository, client output.SupabaseManagementClient, redirectURI, secretKey, keyID string) *UseCase {
	return &UseCase{repository: repository, client: client, redirectURI: redirectURI, secretKey: secretKey, keyID: keyID, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
