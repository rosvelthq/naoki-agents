# API & Usecase Hardening

Restructure the API presentation layer and usecase organization to match
the hexagonal patterns established in the reference codebase.

## Problem

The current `src/presentation/api/` layer conflates HTTP handling with
business logic. Handlers clone repos, discover schemas, and orchestrate
multi-step flows directly. Usecases are flat files without a consistent
command/response contract. This makes the code hard to test, extend, and
reason about.

## Target state

```
src/
├── core/
│   ├── application/
│   │   └── usecases/
│   │       ├── projects/
│   │       │   ├── create/       # command.go, response.go, use_case.go
│   │       │   ├── get/
│   │       │   ├── list/
│   │       │   ├── delete/
│   │       │   ├── repositories/
│   │       │   │   ├── add/
│   │       │   │   ├── list/
│   │       │   │   └── remove/
│   │       │   ├── directives/
│   │       │   │   ├── add/
│   │       │   │   ├── list/
│   │       │   │   └── remove/
│   │       │   └── isstrackers/
│   │       │       ├── add/
│   │       │       ├── list/
│   │       │       └── remove/
│   │       ├── issues/
│   │       │   └── sync/
│   │       └── jobs/
│   │           ├── process/
│   │           ├── cancel/
│   │           └── retry/
│   └── ports/
│       ├── input/                # future: event-driven interfaces
│       └── output/               # existing repository & service ports
├── adapters/
│   └── httpapi/
│       └── platform/
│           ├── server.go         # HTTP server config
│           ├── routes.go         # route registration
│           ├── platform.go       # handler constructors
│           ├── handlers/
│           │   ├── projects/     # handler.go, dto.go
│           │   └── health/       # handler.go
│           └── internal/
│               ├── middleware/    # auth.go
│               ├── httputil/     # json.go, errors.go
│               └── authctx/      # context injection
└── presentation/
    ├── api/
    │   ├── main.go               # entry point (thin)
    │   └── bootstrap.go          # dependency wiring
    └── naoki/                    # CLI (unchanged)
```

## Steps

Each step is self-contained and can be merged independently.

| Order | File | Summary |
|-------|------|---------|
| 1 | [01-usecase-packages.md](./01-usecase-packages.md) | Split usecases into per-operation packages with command/response/use_case |
| 2 | [02-httpapi-adapter.md](./02-httpapi-adapter.md) | Move HTTP API from presentation to adapters, split handlers by domain |
| 3 | [03-httputil-and-middleware.md](./03-httputil-and-middleware.md) | Extract shared HTTP utilities and auth middleware |
| 4 | [04-thin-presentation.md](./04-thin-presentation.md) | Reduce presentation/api to bootstrap + main |
| 5 | [05-ports-split.md](./05-ports-split.md) | Organize ports into input/output directories |

## Principles

- Each usecase owns its command (input DTO) and response (output DTO).
- Handlers are thin: validate HTTP request, build command, call usecase, map response.
- Business logic (repo cloning, schema discovery, orchestration) lives in usecases, not handlers.
- Adapters depend on core ports; core never imports adapters.
