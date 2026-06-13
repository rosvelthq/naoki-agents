# [RSC-04] Code shape

Reference patterns for service packages. Illustrative examples — not a fixed scaffold like use cases.

Path: [RSC-01] Service placement. Root files: [RSC-02] Package scaffold. Contract: [RSC-03] Interface contract.

---

## Applicability

Every service package at `core/application/services/{group}/{service}/`.

Support packages under `{service}/library/` are not service packages; they follow [RSC-02] `library/` boundary rules only.

---

## Contract

Every service **MUST** satisfy [RSC-02] root layout and [RSC-03] interface contract:

- `NewService` — sole exported constructor; returns `interfaces.{Service}Service`; **MUST NOT** return an error
- Interface assertion — compile-time check for each concrete type `NewService` may return ([RSC-03])
- Exported methods — implement `interfaces.{Service}Service`; `context.Context` first parameter
- Tests — package `{service}`; fakes in `_test.go` files alongside the code under test

Internal representation — whether logic lives in one struct or several — is **not** prescribed. Name and export visibility of the concrete type are likewise free: an exported `BroadcastService` struct, an unexported helper type, or another layout are all valid when `NewService` returns `interfaces.{Service}Service`. Match the service; do not copy example identifiers as a scaffold.

---

## Statelessness

The implementation type **MAY** hold injected dependencies and static configuration.

The service **MUST NOT** store mutable **domain** state specific to one invocation across method boundaries (e.g. the current ticket being processed).

Infrastructure state that is concurrency-safe and not authoritative for domain truth **MAY** exist when the capability requires it (deduplication, caches, rate limiting, circuit breakers, metrics). Document non-obvious lifecycle behavior on the interface or constructor.

---

## Dependency wiring policy

| Dependency kind | Policy |
| --------------- | ------ |
| **Required** | `NewService` **MUST** reject invalid wiring — typically by panicking when a required dependency is `nil`. It **MAY** validate directly or delegate to a private constructor that returns `(*ConcreteType, error)` and panic on that error. Methods **MUST NOT** treat a missing required port as success. |
| **Optional** | Model explicitly: inject a noop implementation, use an optional type, or document and test the degraded path. **MUST NOT** silently drop work (e.g. swallowing publish because `pub == nil`). |

A service instance **MUST NOT** exist with a missing required dependency. Optional capabilities **MUST NOT** be represented as `nil` required ports that methods paper over at runtime.

---

## Reference: `broadcast`

Small service; publish logic in a dedicated action file. Example uses an **exported** struct — one valid shape, not the only one.

### `broadcast_service.go`

```go
// Package broadcast publishes domain transition envelopes to realtime channels.
package broadcast

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type BroadcastService struct {
	pub output.BroadcastPublisher
}

var _ interfaces.BroadcastService = (*BroadcastService)(nil)

func NewService(pub output.BroadcastPublisher) interfaces.BroadcastService {
	if pub == nil {
		panic("broadcast: publisher is required")
	}
	return &BroadcastService{pub: pub}
}
```

### `svc_publish.go`

```go
func (s *BroadcastService) Publish(ctx context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	for _, in := range envelopes {
		// validate, normalize, map to domain envelope, fan-out per channel
	}
	return nil
}
```

### `broadcast_test.go` / `svc_publish_test.go`

```go
func TestPublish_ForwardsChannelsAndEnvelope(t *testing.T) {
	pub := &fakePublisher{}
	svc := NewService(pub)
	err := svc.Publish(context.Background(), testBroadcastEnvelope{ /* ... */ })
	// assert on pub.calls
}
```

---

## Reference: `jobdispatch`

One method accepts variadic **interface-typed requests**; new kinds are added without interface growth.

- `Enqueue(ctx, requests ...interfaces.JobEnqueueRequest)` remains the only method.
- Each kind implements `JobEnqueueRequest` per [RSC-03] Companion types (typically `core/application/library/jobenqueue/<kind>/`).
- Optional capability interfaces (`JobEnqueueLockKey`, `JobEnqueuePriority`) extend individual requests — not `JobDispatchService`.

### `jobdispatch_service.go`

```go
type JobDispatchService struct {
	queue output.JobQueue
}

var _ interfaces.JobDispatchService = (*JobDispatchService)(nil)

func NewService(queue output.JobQueue) interfaces.JobDispatchService {
	if queue == nil {
		panic("jobdispatch: queue is required")
	}
	return &JobDispatchService{queue: queue}
}
```

### `svc_enqueue.go`

```go
func (s *JobDispatchService) Enqueue(ctx context.Context, requests ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	// orchestration: validate, map, call queue port
}
```

When a service depends on other services, inject `interfaces.*` types — never concrete sibling packages:

```go
type TicketMoveService struct {
	dispatch  interfaces.JobDispatchService
	broadcast interfaces.BroadcastService
	tickets   output.TicketRepository
}
```

---

## Per-file shape

### `{service}_service.go`

Constructor, injected ports and services, interface assertion(s). Exported methods **MAY** live here when the service is small ([RSC-02]).

### `svc_{action}.go`

Single exported method plus private helpers in the same file.

Package-level orchestration functions **MUST NOT** be used.

Extra structs that hold ports and expose `Run()` **MUST NOT** be used — keep ports on the type returned by `NewService`, not on auxiliary runner types.

### `svc_{action}_test.go`

Table-driven or scenario tests against `NewService(...)`. Mock ports and sibling services with fakes in the test file.

### Optional `{service}_test.go`

Constructor validation tests, shared fakes, or tests that span multiple actions.

### Errors

Sentinel errors **MAY** be declared in `{service}_service.go` when callers must distinguish failure classes:

```go
var ErrTicketNotFound = errors.New("ticket not found")
```

Prefer domain or port errors when they already express the invariant.
