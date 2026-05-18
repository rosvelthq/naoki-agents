package dependencies

import (
	"database/sql"
	"errors"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

type Dependencies struct {
	Config config.Config
	DB     *sql.DB

	Repos    Repos
	Infra    InfraDeps
	UseCases UseCaseDeps
	Services ServiceDeps
}

// Close releases database and container runtime resources.
func (d *Dependencies) Close() error {
	var errs []error
	if d.Infra.ContainerRuntime != nil {
		if c, ok := d.Infra.ContainerRuntime.(interface{ Close() error }); ok {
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
