package start

import (
	"errors"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repository output.SupabaseIntegrationRepository
	client     output.SupabaseManagementClient
	secretKey  string
	keyID      string
	now        func() time.Time
}

func NewUseCase(repository output.SupabaseIntegrationRepository, client output.SupabaseManagementClient, secretKey, keyID string) *UseCase {
	return &UseCase{repository: repository, client: client, secretKey: secretKey, keyID: keyID, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

var errInvalidReturnPath = errors.New("return_path must be an application-relative path")
