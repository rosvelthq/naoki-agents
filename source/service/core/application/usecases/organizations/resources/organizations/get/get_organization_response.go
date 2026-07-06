package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Organization organization.Organization
	// LogoSignedURL is a short-lived signed URL to the org logo (D-27). Empty
	// when no logo is set or storage is disabled.
	LogoSignedURL string
}
