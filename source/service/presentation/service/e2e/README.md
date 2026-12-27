# End-to-end (integration) tests

Tests live under this directory (`//go:build integration`). **Full documentation** (layout, env, run commands, CI, route coverage) is in [`docs/source/service/presentation/service/`](../../../../../docs/source/service/presentation/service/README.md):

| Doc | |
|-----|---|
| [E2E integration tests](../../../../../docs/source/service/presentation/service/e2e-integration-tests.md) | Prerequisites, env vars, how to run, CI |
| [HTTP route ↔ E2E coverage](../../../../../docs/source/service/presentation/service/http-route-e2e-coverage.md) | Selected routes and their integration tests |

Implementation references: [`adapters/httpapi/platform/routes.go`](../../../adapters/httpapi/platform/routes.go), OpenAPI [`adapters/httpapi/platform/docs/openapi.yaml`](../../../adapters/httpapi/platform/docs/openapi.yaml).

Quick run (from `presentation/service`):

```bash
go test -tags=integration -v ./e2e/...
```
