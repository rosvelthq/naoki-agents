package verifyotp

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	AccountID    string
}
