package dependencies

import (
	"database/sql"
	"errors"

	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

type Dependencies struct {
	Config config.Config
	DB     *sql.DB

	App      *composition.App
	Repos    Repos
	Infra    InfraDeps
	UseCases UseCaseDeps
	Services ServiceDeps
}

// Close releases database and environments provider resources.
func (d *Dependencies) Close() error {
	var errs []error
	if d.Infra.EnvironmentsProvider != nil {
		if c, ok := d.Infra.EnvironmentsProvider.(interface{ Close() error }); ok {
			if err := c.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if d.DB != nil {
		if err := d.DB.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
