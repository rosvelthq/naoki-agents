package start

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

const (
	stateTTL    = 15 * time.Minute
	nonceBytes  = 16
	installPath = "/apps/%s/installations/new"
)

// Config holds the static install URL inputs. AppSlug is the GitHub App's
// public slug (e.g. `naoki-staging`). BaseURL defaults to https://github.com.
type Config struct {
	AppSlug string
	BaseURL string
}

type UseCase struct {
	cfg    Config
	signer output.InstallStateSigner
	now    func() time.Time
}

func NewUseCase(cfg Config, signer output.InstallStateSigner) *UseCase {
	return &UseCase{cfg: cfg, signer: signer, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
