package composition

import (
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	"naokiagents/service/core/application/interfaces"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/infrastructure/di"
)

// registerRepoFileService wires the shared repository-file resolver once for
// both environment and worker use cases. Production worker wiring used this
// same GitHub reader whenever no test override was supplied, so keep that
// behavior at the composition root where the service has a single owner.
func registerRepoFileService(app *App, deps RegisterDeps) {
	if deps.VCSRegistry == nil {
		return
	}
	blobReader := ghblobreader.NewReader(deps.VCSRegistry)
	AddScoped(app, func(di.Resolver) (interfaces.NaokifileResolver, error) {
		return resolverepofile.NewService(deps.Platform.VCSRepository, blobReader, deps.Platform.Naokifile), nil
	})
}
