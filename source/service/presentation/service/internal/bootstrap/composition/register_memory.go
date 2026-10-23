package composition

import (
	"context"
	"time"

	orgdirectiverepo "naokiagents/service/adapters/repositories/orgdirectiverepository/postgresql"
	orgnoterepo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	platformnoterepo "naokiagents/service/adapters/repositories/platformnoterepository/postgresql"
	usernoterepo "naokiagents/service/adapters/repositories/usernoterepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/knowledge"
	assistanthelp "naokiagents/service/core/application/services/chat/assistanthelp"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	agentmemory "naokiagents/service/core/application/services/memory/agentmemory"
	naokifilememory "naokiagents/service/core/application/services/memory/naokifilememory"
	orgmemory "naokiagents/service/core/application/services/memory/orgmemory"
	platformseeding "naokiagents/service/core/application/services/memory/platformseeding"
	sessionmemory "naokiagents/service/core/application/services/memory/sessionmemory"
	usermemory "naokiagents/service/core/application/services/memory/usermemory"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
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
	orgRepo := orgnoterepo.NewRepository(deps.PG)
	userRepo := usernoterepo.NewRepository(deps.PG)

	AddSingleton(app, func(di.Resolver) (output.PlatformNoteReader, error) {
		return platformRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.PlatformNoteSeeder, error) {
		return platformRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.OrgNoteRepository, error) {
		return orgRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.OrgNoteManagementRepository, error) {
		return orgRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.UserNoteRepository, error) {
		return userRepo, nil
	})
	AddSingleton(app, func(di.Resolver) (output.UserMemoryRepository, error) {
		return userRepo, nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.UserMemoryService, error) {
		return usermemory.NewService(di.MustGet[output.UserMemoryRepository](r)), nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.SessionMemoryService, error) {
		return sessionmemory.NewService(
			di.MustGet[output.OrgNoteManagementRepository](r),
			di.MustGet[output.PlatformNoteReader](r),
		), nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.OrgMemoryService, error) {
		return orgmemory.NewService(
			di.MustGet[output.OrgNoteManagementRepository](r),
			approvedDirectiveCreator(deps),
			deps.TxMgr,
		), nil
	})

	agentMemory := agentmemory.NewService(platformRepo, orgRepo, userRepo)
	AddSingleton(app, func(di.Resolver) (interfaces.AgentMemoryService, error) { return agentMemory, nil })
	AddSingleton(app, func(di.Resolver) (interfaces.AssistantMemoryService, error) { return agentMemory, nil })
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

// approvedDirectiveCreator creates the directive an approved proposal becomes
// through the directives create use case, bound to the proposal's org. The
// memory service is a singleton, so the use case cannot come from the request
// scope; it is built per call on the org it is given and runs on ctx, which
// carries the approval's transaction.
func approvedDirectiveCreator(deps RegisterDeps) orgmemory.DirectiveCreator {
	return func(ctx context.Context, draft orgmemory.DirectiveDraft) (string, error) {
		repo := orgdirectiverepo.NewRepository(deps.PG, currentorganization.New(draft.OrganizationID))
		resp, err := createdirective.NewUseCase(repo).Execute(ctx, createdirective.Command{
			Name:        draft.Name,
			Description: draft.Description,
			Content:     draft.Content,
			Kind:        draft.Kind,
			Rel:         draft.Rel,
		})
		if err != nil {
			return "", err
		}
		return resp.Directive.ID, nil
	}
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
