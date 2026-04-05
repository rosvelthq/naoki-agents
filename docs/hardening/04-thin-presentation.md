# Step 4: Thin presentation layer

## Goal

Reduce `src/presentation/api/` to two files: an entry point and a
dependency wiring container. All HTTP logic lives in the adapter (step 2).

## Why

The presentation layer's only job is to:

1. Load configuration.
2. Wire dependencies (adapters → usecases → handlers).
3. Start the server.
4. Handle graceful shutdown.

It should not contain route definitions, handlers, DTOs, or HTTP utilities.
Those belong in the adapter.

## Target layout

```
src/presentation/api/
├── main.go           # entry point: load config, call bootstrap, run
└── bootstrap.go      # dependency wiring: returns a ready-to-run App
```

## What changes

### 1. `bootstrap.go` (replaces `wire.go`)

Returns a fully wired `App` struct.

```go
package main

type App struct {
    server *http.Server
    db     *sqliteinfra.DB
    logger ports.Logger
}

func Bootstrap() (*App, error) {
    // 1. Config
    cfg := loadConfig()

    // 2. Infrastructure
    db, err := sqliteinfra.Open(cfg.DBPath)
    // ...migrations...

    // 3. Adapters (output ports)
    registry := projectregistry.New(db)
    schemaStore := schemastore.New(db)
    llm := newLLMClient(cfg)
    auth := staticauth.New(cfg)
    tracker := notion.New(cfg)

    // 4. Usecases
    createProject := create.New(registry, schemaStore, tracker, llm, logger)
    listProjects := list.New(registry, logger)
    getProject := get.New(registry, logger)
    deleteProject := delete.New(registry, logger)
    // ...all other usecases...

    // 5. HTTP adapter
    handler := projects.NewHandler(createProject, listProjects, getProject, deleteProject, ...)
    mux := http.NewServeMux()
    platform.RegisterRoutes(mux, auth, handler)
    server := platform.NewServer(cfg.Addr, mux)

    return &App{server: server, db: db, logger: logger}, nil
}
```

### 2. `main.go` (simplified)

```go
package main

func main() {
    app, err := Bootstrap()
    if err != nil {
        log.Fatalf("bootstrap: %v", err)
    }

    // Start server in goroutine
    go func() {
        if err := app.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
            log.Fatalf("server: %v", err)
        }
    }()

    app.logger.Info("api server started", ports.Field{Key: "addr", Value: app.server.Addr})

    // Wait for shutdown signal
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
    <-quit

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    app.server.Shutdown(ctx)
    app.db.Close()
}
```

### 3. Delete old files

- `src/presentation/api/handlers.go` → already moved to adapter in step 2
- `src/presentation/api/dto.go` → already moved to handler DTOs in step 2
- `src/presentation/api/wire.go` → replaced by `bootstrap.go`

### 4. Update `go.mod` imports

Any code that imported `presentation/api` types (DTOs, handlers) now
imports from `adapters/httpapi/platform/handlers/projects`.

## Parallel with naoki presentation

`src/presentation/naoki/` already follows this pattern (main.go + wire.go +
start.go). After this step, both presentation layers are consistent:

```
presentation/
├── api/          # bootstrap + main (HTTP server)
└── naoki/        # bootstrap + main (CLI workers)
```

## How to verify

- `src/presentation/api/` contains only `main.go` and `bootstrap.go`.
- `go build ./src/presentation/api/` succeeds.
- Server starts and all endpoints respond correctly.
