# POST /v1/organizations

Authenticated caller creates a new organization and becomes its sole owner. Follow with [get-current-organization.md](./get-current-organization.md) to read it back. No `X-Organization-Id` header — the org does not exist yet.

## HTTP chain

Request hits the root mux, then the `/v1/` subtree:

`Recovery` → `authMw` (`middleware.Auth`) → `Handler.CreateOrganization`

Not applied: `orgMw`, `requirePerm` (route is on the auth-only `protected` mux, not `orgProtected`).

`authMw` reads `Authorization: Bearer <token>`, validates via `output.AuthProvider.ValidateToken`, and stores the account in context (`authctx.WithAccount`).

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …` (required) |
| Body JSON | `name` (required), `namespace` (optional) |

`httputil.DecodeBody` unmarshals into `CreateOrganizationRequest`. Malformed JSON → `400` with decode error text.

## Handler (`CreateOrganization`)

1. `authctx.AccountFromContext` → `acct.ID` for the creator.
2. Decode body; on failure → `400`.
3. `createOrg.Execute` with `createorganization.Command{AccountID, Name, Namespace}`.
4. Use-case error → `usecasehttperr.WriteUseCaseError` (`400` for `orgcommand.*` validation, domain errors per mapper).
5. Success → `201` + `OrganizationDTO` via `toOrganizationDTO`.

## Use case (`createorganization.UseCase.Execute`)

1. Reject empty `AccountID` or blank `Name` → `orgcommand.ErrAccountIDRequired` / `orgcommand.ErrNameRequired`.
2. Resolve `namespace`: use trimmed `cmd.Namespace`, or `slugify(cmd.Name)` when empty.
3. Validate namespace length 3–64 (`orgcommand.ErrNamespaceLength`) and pattern `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` (`orgcommand.ErrNamespaceFormat`).
4. Build `organization.Organization` with name, namespace, `CreatorAccountID`.
5. `txMgr.Begin` → transactional context.
6. `orgs.Create` → insert row, assign `org.ID`.
7. `organizationmembership.Service.AddOwnerMember(txCtx, orgID, accountID)` — `AddMember` + owner flag (`UpdateMember`); **must run inside the open transaction**.
8. `tx.Commit`; rollback on any failure.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.Create` | `organizationrepository/postgresql/create.go` | `INSERT INTO org_organizations` |
| `organizationmembership.Service.AddOwnerMember` | `services/organizationmembership/svc_add_owner.go` | member row + owner flag (transactional) |
| `TxManager.Begin` | PostgreSQL tx manager (bootstrap) | atomic org + membership |

## Effects

- One row in `org_organizations`.
- One row in `org_members` (creator, owner, ACTIVE).
- No jobs enqueued.

## Response

| Status | Body |
|--------|------|
| `201` | `{ "id", "name", "namespace", "creatorAccountId" }` |
| `400` | validation / use-case errors |
| `401` | missing/invalid bearer (middleware) |

## Code index

- Route: `source/service/adapters/httpapi/platform/routes.go` (`protected.HandleFunc`)
- Handler: `handlers/organizations/create.go`
- DTO: `handlers/organizations/dto.go`
- Use case: `core/application/usecases/organizations/resources/organizations/create/create_organization_execute.go`
- Wiring: `presentation/service/internal/bootstrap/bootstrap.go` (`createOrg`), `main.go` (`NewOrganizationsHandler`)
