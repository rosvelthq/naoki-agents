# GET /v1/me/organizations

Returns every organization the authenticated account belongs to, with membership flags and optional org role id.

## Wire

Protected route (same stack as logout):

```go
protected.HandleFunc("GET /v1/me/organizations", authH.ListMyOrganizations)
mux.Handle("/v1/", middleware.Recovery()(authMw(protected)))
```

**Recovery** → **authMw** → handler. No `orgMw`, no RBAC permission check.

Bootstrap: `listorganizations.NewUseCase(organizations)` exposed as `deps.ListMyOrganizations`.

## Request

- `Authorization: Bearer <accessToken>` required.
- No body or org header.

## Handler (`ListMyOrganizations`)

`handlers/auth/list_my_organizations.go`:

1. Read account from context → `401` if absent.
2. `h.listOrganizations.Execute(ctx, listorganizations.Command{AccountID: acct.ID})`.
3. Map each item to `OrganizationMembershipDTO`:
   - `isAdministrator` = `CreatorAccountID == acct.ID`
   - `isOrganizationOwner`, `name`, `id`, optional `role` from `RoleID` pointer
4. `200` + `{ "organizations": [...] }`.
5. UC error → `500`.

Handler does not use `h.orgs` directly; only the list use case touches the repository.

## Use case — `organizations/list`

`usecases/organizations/resources/organizations/list/list_organizations_execute.go`:

1. Reject empty `AccountID`.
2. `orgs.ListByAccount(ctx, accountID)`.

## Adapters

`OrganizationRepository.ListByAccount` — `adapters/repositories/organizationrepository/postgresql/list_by_account.go`:

- Joins `org_organizations` and `org_members` for the account.
- Returns `OrganizationWithMembership` (id, name, namespace, creator, owner flag, role id).

## Effects

Read-only Postgres query. No jobs.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "organizations": [{ "id", "name", "isAdministrator", "isOrganizationOwner", "role"? }] }` |
| `401` | Not authenticated |
| `500` | DB / use case error |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler / DTO | `source/service/adapters/httpapi/platform/handlers/auth/list_my_organizations.go`, `dto.go` |
| List UC | `source/service/core/application/usecases/organizations/resources/organizations/list/list_organizations_execute.go` |
| SQL | `source/service/adapters/repositories/organizationrepository/postgresql/list_by_account.go` |
| Bootstrap | `source/service/presentation/service/internal/bootstrap/bootstrap.go` — `listMyOrgs` |
