# Step 3: HTTP utilities and middleware

## Goal

Extract shared HTTP concerns into internal packages under the httpapi adapter:

```
src/adapters/httpapi/platform/internal/
├── httputil/
│   ├── json.go       # DecodeJSON, WriteJSON
│   └── errors.go     # WriteError, standard error response
├── middleware/
│   └── auth.go       # Bearer token validation
└── authctx/
    └── authctx.go    # WithAccount / AccountFromContext
```

## Why

The current `handlers.go` has inline `writeJSON` and `writeError` helpers.
These are HTTP adapter concerns shared across all handlers — they should
live in a reusable internal package.

Auth middleware does not exist yet in the API layer (the current API is
unauthenticated). The reference codebase shows how to add it cleanly
without polluting handlers.

## What changes

### 1. `httputil/json.go`

```go
package httputil

import (
    "encoding/json"
    "net/http"
)

func DecodeJSON(r *http.Request, dst any) error {
    defer r.Body.Close()
    dec := json.NewDecoder(r.Body)
    dec.DisallowUnknownFields()
    return dec.Decode(dst)
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    json.NewEncoder(w).Encode(v)
}
```

### 2. `httputil/errors.go`

```go
package httputil

type ErrorResponse struct {
    Error   string `json:"error"`
    Code    string `json:"code,omitempty"`
    Details any    `json:"details,omitempty"`
}

func WriteError(w http.ResponseWriter, status int, msg string) {
    WriteJSON(w, status, ErrorResponse{Error: msg})
}

func WriteErrorWithCode(w http.ResponseWriter, status int, code, msg string) {
    WriteJSON(w, status, ErrorResponse{Error: msg, Code: code})
}
```

### 3. `authctx/authctx.go`

Context key for the authenticated account, following the reference pattern.

```go
package authctx

import (
    "context"
    "naoki/core/ports"
)

type ctxKey struct{}

func WithAccount(ctx context.Context, acct ports.Account) context.Context {
    return context.WithValue(ctx, ctxKey{}, acct)
}

func AccountFromContext(ctx context.Context) (ports.Account, bool) {
    acct, ok := ctx.Value(ctxKey{}).(ports.Account)
    return acct, ok
}
```

### 4. `middleware/auth.go`

Validates the Bearer token and injects the account into context.
Currently Naoki uses a static auth provider — this middleware calls
`AuthProvider.CurrentAccount(ctx)` or validates a token header.

```go
package middleware

import (
    "net/http"
    "strings"

    "naoki/adapters/httpapi/platform/internal/authctx"
    "naoki/adapters/httpapi/platform/internal/httputil"
    "naoki/core/ports"
)

func Auth(auth ports.AuthProvider) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // For static auth: just inject the current account
            acct, err := auth.CurrentAccount(r.Context())
            if err != nil {
                httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
                return
            }
            ctx := authctx.WithAccount(r.Context(), acct)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}
```

### 5. Update handlers

Replace inline helpers in every handler file:

```diff
- writeJSON(w, http.StatusOK, resp)
+ httputil.WriteJSON(w, http.StatusOK, resp)

- writeError(w, http.StatusBadRequest, err.Error())
+ httputil.WriteError(w, http.StatusBadRequest, err.Error())
```

### 6. Wire middleware in `routes.go`

```go
func RegisterRoutes(mux *http.ServeMux, auth ports.AuthProvider, ph *projects.Handler) {
    authMiddleware := middleware.Auth(auth)

    // Public
    mux.HandleFunc("GET /healthz", health.Check)

    // Protected
    protected := authMiddleware(projectRoutes(ph))
    mux.Handle("/v1/", protected)
}
```

## How to verify

- `go vet ./src/adapters/httpapi/platform/internal/...` passes.
- Handlers use `httputil` instead of local helpers — grep for `writeJSON` finds zero hits.
- Auth middleware injects account into context for all `/v1/` routes.
