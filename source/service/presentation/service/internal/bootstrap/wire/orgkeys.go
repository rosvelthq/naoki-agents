package wire

import (
	"context"
	"fmt"
	"os"

	"naokiagents/service/adapters/keywrapper/awskms"
	"naokiagents/service/adapters/keywrapper/local"
	orgkeyrepo "naokiagents/service/adapters/repositories/orgdatakeyrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/orgkeys"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

// newOrgKeys picks the master-key keeper for per-organization data keys: AWS
// KMS when a key is configured, a local master key otherwise (local and
// self-hosted installs), or nothing — features that need it then stay off.
func newOrgKeys(cfg config.SecretsConfig, pg *postgresql.Client) (interfaces.OrgKeysService, error) {
	var wrapper output.KeyWrapper
	switch {
	case cfg.KMSKeyID != "":
		w, err := awskms.New(context.Background(), cfg.KMSKeyID, cfg.KMSRegion)
		if err != nil {
			return nil, fmt.Errorf("org keys: %w", err)
		}
		wrapper = w
	case cfg.LocalMasterKey != "":
		w, err := local.New(cfg.LocalMasterKey)
		if err != nil {
			return nil, fmt.Errorf("org keys: %w", err)
		}
		wrapper = w
	default:
		fmt.Fprintln(os.Stderr, "org keys: no INTERNAL__SECRETS__KMS__KEY_ID or INTERNAL__SECRETS__LOCAL_MASTER_KEY; per-organization encryption is off")
		return nil, nil
	}
	return orgkeys.NewService(orgkeyrepo.NewRepository(pg), wrapper), nil
}
