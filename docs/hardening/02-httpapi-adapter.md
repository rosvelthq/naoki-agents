# Step 2: HTTP API as adapter

## Goal

Move the HTTP API from `src/presentation/api/` to `src/adapters/httpapi/platform/`,
splitting the monolithic `handlers.go` into domain-scoped handler packages.

## Why

In hexagonal architecture the HTTP layer is an **adapter** — it translates
HTTP requests into usecase commands and usecase responses into HTTP responses.
It is not presentation (which is just the bootstrap/entry point).

The current `handlers.go` is ~600 lines handling 12+ endpoints in a single
struct. This makes it hard to:

- Find the handler for a specific endpoint.
- Add a new resource without touching unrelated code.
- Test handlers in isolation.

## Target layout

```
src/adapters/httpapi/platform/
├── server.go                 # net/http server config (timeouts, addr)
├── routes.go                 # mux setup, route registration
├── platform.go               # NewPlatformHandler() — constructor that accepts all sub-handlers
├── handlers/
│   ├── projects/
│   │   ├── handler.go        # ProjectsHandler struct + endpoint methods
│   │   └── dto.go            # request/response DTOs + mappers
│   └── health/
│       └── handler.go        # GET /healthz
└── internal/
    ├── middleware/            # (step 3)
    ├── httputil/              # (step 3)
    └── authctx/              # (step 3)
```

## What changes

### 1. Create `server.go`

Owns the `http.Server` configuration (address, timeouts, TLS).
Exposes `NewServer(addr string, handler http.Handler) *http.Server`.

```go
package platform

func NewServer(addr string, handler http.Handler) *http.Server {
    return &http.Server{
        Addr:         addr,
        Handler:      handler,
        ReadTimeout:  15 * time.Second,
        WriteTimeout: 30 * time.Second,
        IdleTimeout:  60 * time.Second,
    }
}
```

### 2. Create `routes.go`

Registers all routes on the mux. Receives sub-handlers as arguments.

```go
package platform

func RegisterRoutes(mux *http.ServeMux, ph *projects.Handler) {
    // Health
    mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
    })

    // Projects
    mux.HandleFunc("POST /v1/projects", ph.Create)
    mux.HandleFunc("POST /v1/projects/list", ph.List)       // or GET with query params
    mux.HandleFunc("POST /v1/projects/{name}", ph.Show)
    mux.HandleFunc("DELETE /v1/projects/{name}", ph.Delete)

    // Sub-resources
    mux.HandleFunc("POST /v1/projects/{name}/repositories", ph.AddRepositories)
    mux.HandleFunc("POST /v1/projects/{name}/repositories/list", ph.ListRepositories)
    mux.HandleFunc("POST /v1/projects/{name}/repositories/remove", ph.RemoveRepositories)
    // ... same for directives, isstrackers
}
```

### 3. Create `handlers/projects/handler.go`

The handler struct holds **usecase instances**, not raw ports.

```go
package projects

type Handler struct {
    createProject       *create.UseCase
    listProjects        *list.UseCase
    getProject          *get.UseCase
    deleteProject       *delete.UseCase
    addRepos            *repoadd.UseCase
    listRepos           *repolist.UseCase
    removeRepos         *reporemove.UseCase
    addDirectives       *diradd.UseCase
    listDirectives      *dirlist.UseCase
    removeDirectives    *dirremove.UseCase
    addTrackers         *trackeradd.UseCase
    listTrackers        *trackerlist.UseCase
    removeTrackers      *trackerremove.UseCase
}

func NewHandler(...all usecases...) *Handler
```

Each method is thin:

```go
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
    var req CreateProjectRequest
    if err := httputil.DecodeJSON(r, &req); err != nil {
        httputil.WriteError(w, http.StatusBadRequest, err.Error())
        return
    }

    cmd := create.Command{
        AccountID:    authctx.AccountFromContext(r.Context()).ID,
        Name:         req.Name,
        BaseBranch:   req.BaseBranch,
        Repositories: mapRepoRefs(req.Repositories),
        // ...
    }

    resp, err := h.createProject.Execute(r.Context(), cmd)
    if err != nil {
        httputil.WriteError(w, http.StatusInternalServerError, err.Error())
        return
    }

    httputil.WriteJSON(w, http.StatusCreated, toCreateResponse(resp))
}
```

### 4. Create `handlers/projects/dto.go`

DTOs are **handler-local** — they define the HTTP contract, not the domain.

```go
package projects

// --- Requests ---

type CreateProjectRequest struct {
    Name         string             `json:"name"`
    BaseBranch   string             `json:"baseBranch"`
    Repositories []RepositoryRefDTO `json:"repositories"`
    IssTrackers  []IssTrackerRefDTO `json:"isstrackers"`
    Directives   []DirectiveRefDTO  `json:"directives"`
}

// --- Responses ---

type CreateProjectResponse struct {
    Name       string `json:"name"`
    BaseBranch string `json:"baseBranch"`
}

// --- Mappers ---

func mapRepoRefs(dtos []RepositoryRefDTO) []create.RepositoryRef { ... }
func toCreateResponse(r create.Response) CreateProjectResponse { ... }
```

### 5. Delete old files

Once handlers and usecases are wired:

- Delete `src/presentation/api/handlers.go`
- Delete `src/presentation/api/dto.go`
- `main.go` and `wire.go` move to step 4

## Migration strategy

To avoid a big-bang rewrite:

1. Create the adapter package structure first.
2. Move one handler at a time (start with `healthz`, then `createProject`).
3. Keep old handlers working via a compatibility shim in `main.go` until all are moved.
4. Delete old code once all routes point to new handlers.

## How to verify

- `go build ./src/adapters/httpapi/...` compiles.
- All existing API tests pass with updated imports.
- `curl` smoke tests against each endpoint return identical responses.
