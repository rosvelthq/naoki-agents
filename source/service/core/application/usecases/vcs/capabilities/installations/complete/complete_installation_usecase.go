package complete

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	signer        output.InstallStateSigner
	appClient     output.VCSAppClient
	installations output.VCSInstallationRepository
}

func NewUseCase(
	signer output.InstallStateSigner,
	appClient output.VCSAppClient,
	installations output.VCSInstallationRepository,
) *UseCase {
	return &UseCase{signer: signer, appClient: appClient, installations: installations}
}

// Execute validates the signed state, fetches verified installation metadata
// from the provider, and upserts the global installation record. The
// authenticated caller must match the user the state was issued to.
var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
