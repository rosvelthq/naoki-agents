package composition

import (
	"context"
	"time"

	orgnoterepo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	platformnoterepo "naokiagents/service/adapters/repositories/platformnoterepository/postgresql"
	usernoterepo "naokiagents/service/adapters/repositories/usernoterepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/knowledge"
	assistanthelp "naokiagents/service/core/application/services/chat/assistanthelp"
	agentmemory "naokiagents/service/core/application/services/memory/agentmemory"
	naokifilememory "naokiagents/service/core/application/services/memory/naokifilememory"
	platformseeding "naokiagents/service/core/application/services/memory/platformseeding"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

const platformSeedTimeout = 30 * time.Second

// registerMemory wires the three memory repositories and the services over
// them. The repositories take their owner (org, account) per call, so they are
// singletons and not bound to the request's organization scope.
func registerMemory(app *App, deps RegisterDeps) {
	platformRepo := platformnoterepo.NewRepository(deps.PG)

	AddSingleton(app, func(di.Resolver) (output.PlatformNoteReader, error) {
		return platformRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.PlatformNoteSeeder, error) {
		return platformRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.OrgNoteRepository, error) {
		return orgnoterepo.NewRepository(deps.PG), nil
	})
	AddSingleton(app, func(di.Resolver) (output.UserNoteRepository, error) {
		return usernoterepo.NewRepository(deps.PG), nil
	})

	AddSingleton(app, func(r di.Resolver) (interfaces.AgentMemoryService, error) {
		return agentmemory.NewService(
			di.MustGet[output.PlatformNoteReader](r),
			di.MustGet[output.OrgNoteRepository](r),
			di.MustGet[output.UserNoteRepository](r),
		), nil
	})
	// The NAOKIFILE agent's memory. It checks that a repository belongs to the
	// job's organization before writing, so it holds the global link lookup.
	AddSingleton(app, func(r di.Resolver) (interfaces.NaokifileMemoryService, error) {
		return naokifilememory.NewService(
			di.MustGet[interfaces.AgentMemoryService](r),
			di.MustGet[output.PlatformNoteReader](r),
			di.MustGet[output.OrgNoteRepository](r),
			linkrepo.NewPlatformLookup(deps.PG),
		), nil
	})
	// Rosvelt's public FAQ for the assistant; a singleton so its topic
	// directory is cached across turns.
	AddSingleton(app, func(r di.Resolver) (interfaces.AssistantHelpService, error) {
		return assistanthelp.NewService(di.MustGet[output.PlatformNoteReader](r)), nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.PlatformSeedingService, error) {
		// A malformed embedded seed is caught by the knowledge package tests; at
		// boot it degrades to "no seeds", which Sync refuses to act on.
		seeds, _ := knowledge.Platform()
		return platformseeding.NewService(di.MustGet[output.PlatformNoteSeeder](r), seeds), nil
	})
}

// SeedPlatformNotes syncs the embedded platform notes into the database. It
// never fails the boot: a database or seed problem is logged and boot goes on.
func SeedPlatformNotes(ctx context.Context, app *App, logger output.Logger) {
	scope := app.NewScope()
	defer scope.Close()
	svc, err := di.Get[interfaces.PlatformSeedingService](scope)
	if err != nil {
		logger.Log(domainlog.NewError("memory: platform seeding unavailable", domainlog.Field("error", err.Error())))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, platformSeedTimeout)
	defer cancel()
	res, err := svc.Sync(ctx)
	if err != nil {
		logger.Log(domainlog.NewError("memory: platform seeding failed", domainlog.Field("error", err.Error())))
		return
	}
	logger.Log(domainlog.NewInfo("memory: platform notes synced",
		domainlog.Fields("upserted", res.Upserted, "archived", res.Archived, "skipped", res.Skipped)))
}
