# Phase 0 — Infrastructure (cross-cutting)

**Goal**: Test infrastructure, build pipeline, and CI before writing feature code.

**Depends on**: nothing. Run before or in parallel with Phase 1.

---

## 1. Testing strategy

### Unit tests

Every use case, repository, and adapter gets unit tests. Follow the pattern already established in `src/` (which has test files alongside implementations).

**Service**: test use cases with mock ports. The existing mock adapters (`adapters/authprovider/mock/`, `adapters/issuetracker/mock/`, `adapters/jobqueue/mock/`) provide the pattern — create `adapters/repositories/jobrepository/mock/` for job tests.

**Client**: test engine loop with mock API service adapter and mock tool provider. The engine should be testable without a running service.

**Shared**: DTOs are plain structs — test serialization/deserialization round-trips.

### Integration tests

**Service**: test against a real Supabase local instance (`supabase start`). The job state machine is the highest-risk area:
- Test every valid state transition
- Test invalid transitions are rejected
- Test claim_token validation
- Test stale detection (heartbeat timeout)
- Test LLM proxy with a mock LLM client

**Client**: test API service adapter against a running service instance. Test tool providers against a real filesystem (tmp dir).

### Test commands

```makefile
# Service unit tests
test-service:
	cd source/service && go test ./...

# Client unit tests
test-client:
	cd source/client && go test ./...

# Integration tests (requires supabase running)
test-integration:
	cd source/service && go test -tags=integration ./...
```

### Per-phase verification

Each phase doc ends with a "Verification" section. These should become actual test cases, not just curl commands. The curl examples are useful for manual smoke testing but are not a substitute for automated tests.

---

## 2. Build pipeline

### Service

Standard Go build. No obfuscation needed — runs on our infra.

```makefile
build-service:
	cd source/service && go build -o ../../bin/naoki-service ./presentation/service/
```

### Client

Obfuscated build with garble. This is the binary distributed to users.

```makefile
build-client:
	cd source/client && garble -literals -tiny build \
		-ldflags "-s -w -X main.version=$(VERSION)" \
		-o ../../bin/naoki ./presentation/naoki/

build-client-dev:
	cd source/client && go build \
		-o ../../bin/naoki ./presentation/naoki/
```

Two targets: `build-client` for production (garble), `build-client-dev` for local development (fast, debuggable).

### Version injection

Use `-ldflags -X` to embed version at build time:
```go
// presentation/naoki/main.go
var version = "dev"
```

### Makefile update

Extend the existing root `Makefile` (currently builds the legacy `src/`):

```makefile
# Legacy (to be removed)
build-legacy:
	go build -o naoki ./src/presentation/naoki/

# New
build: build-service build-client
test: test-service test-client
```

---

## 3. CI

Minimum viable CI (GitHub Actions or similar):

```yaml
on: [push, pull_request]
jobs:
  test:
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '1.23' }
      - run: make test
  lint:
    steps:
      - run: golangci-lint run ./source/...
  build:
    steps:
      - run: make build-service
      - run: make build-client-dev  # garble not needed in CI
```

Integration tests run separately (need Supabase), can be triggered manually or on merge to main.

---

## 4. `src/` deprecation plan

The legacy `src/` directory is the migration source. As code moves to `source/`, the original should be marked and eventually removed.

### Rules

- **Never modify `src/`** — it's read-only reference material
- Each phase's migration table (in `current-state.md`) tracks what has moved
- After Phase 4 (last migration), verify no remaining imports or references to `src/`
- Create a final cleanup PR that removes `src/` entirely
- Until then, `src/` stays in the repo as reference — it compiles independently and doesn't interfere with `source/`

---

## 5. GitHub App setup

Phase 3 requires a GitHub App for PR creation. This is an **external prerequisite**, not code.

### What's needed

1. Create a GitHub App in the org (Settings → Developer settings → GitHub Apps)
2. Permissions: `pull_requests: write`, `contents: read`
3. Install the app on target repositories
4. Store credentials in service env vars:
   - `GITHUB_APP_ID`
   - `GITHUB_APP_PRIVATE_KEY` (PEM)
   - `GITHUB_APP_INSTALLATION_ID`

### When

Before Phase 3 starts. No code dependency — just admin setup.

### If not ready

Phase 3 can be tested without the GitHub App by skipping PR creation (job completes, branch is pushed, PR is created manually). The adapter should handle the "no GitHub App configured" case gracefully.

---

## 6. Notion integration setup

Phase 4 is blocked on creating the Notion public integration.

### What's needed

1. Create a Notion integration at notion.so/my-integrations
2. Get the internal integration token
3. Share target databases with the integration
4. Store token in service env vars: `NOTION_TOKEN`

### Mitigation if delayed

Phase 4 code migration can proceed without the token — the adapter code compiles and tests with mocks. End-to-end testing is what's blocked.

**Fallback**: if Notion delays significantly, seed issues directly in the `issues` table via SQL. Phase 3 only needs issues in the DB — it doesn't care how they got there.
