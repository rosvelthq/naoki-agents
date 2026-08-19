# POST /internal/appvars/reload

Operator-only atomic reload of runtime variables and the typed LLM pricing catalog.

## HTTP chain

`platform.RegisterRoutes` → `internalops.Handler.ReloadAppvars` → `AppvarsReloadService.Reload`

## Request

| Part | Value |
|------|-------|
| Header | `X-Appvars-Reload-Secret` from the process-level boot secret |
| Body | none |

The database overlay cannot replace the operator secret. An empty boot secret disables the route with `404`.

## Effects

1. Serialize concurrent reloads.
2. Read every registered dotenv loader and typed catalog table in one read-only `REPEATABLE READ` transaction.
3. Validate the complete revision.
4. Atomically publish it through the `env.GetString` facade.
5. Rebuild configured LLM clients from the published revision.

Failure leaves the previous in-memory revision active.

## Response

| Status | Meaning |
|--------|---------|
| `204` | Revision published. |
| `401` | Secret mismatch. |
| `404` | Operation disabled. |
| `500` | Load or validation failed. |
