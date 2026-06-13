# [RUC-03] Code shape

Reference patterns for use case leaf packages. Self-contained for codegen from **Dependency wiring policy** and **Per-file shape** below.

Path: [RUC-01] Module tree. Root files and `{prefix}`: [RUC-02] Package scaffold.

---

## Applicability

Every use case leaf package on a path defined by [RUC-01].

---

## Contract

Every leaf **MUST** satisfy [RUC-02] root layout and:

- `Execute` — only exported method on `*UseCase`; returns `Response` by value
- Private orchestration — unexported methods on `*UseCase` in `{prefix}_execute.go` only
- `{prefix}_test.go` — external package `{usecase}_test`
- No package-level orchestration functions, extra port-holding structs, or exported helpers on `UseCase`
- `var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)` in `{prefix}_usecase.go`
- `NewUseCase` — sole exported constructor; returns `*UseCase` (concrete), not `interfaces.UseCase[Command, Response]`; **MUST NOT** return an error
- `UseCaseBaseCommand` / `UseCaseBaseResponse` — embed in `Command` / `Response`; defined in `core/application/interfaces/use_case.go`

Adapt to the operation: `{prefix}`, command/response fields, injected ports, validation, domain mapping, mocks.

Preserve across every package: file names and count from [RUC-02]; struct and method names (`UseCase`, `NewUseCase`, `Command`, `Response`, `Execute`).

Bootstrap and adapters wire `*UseCase` directly — unlike services, which return `interfaces.{Service}Service` ([RSC-03]). Service dependencies: [RUC-02] Dependency boundaries.

---

## Dependency wiring policy

| Dependency kind | Policy |
| --------------- | ------ |
| **Required** | `NewUseCase` **MUST** reject invalid wiring — typically by panicking when a required dependency is `nil`. It **MAY** validate directly or delegate to a private constructor that returns `(*UseCase, error)` and panic on that error. `Execute` **MUST NOT** treat a missing required dependency as success. |
| **Optional** | Model explicitly: inject a noop implementation, use an optional type, or document and test the degraded path. **MUST NOT** silently drop work. |

A use case instance **MUST NOT** exist with a missing required dependency. Optional capabilities **MUST NOT** be represented as `nil` required ports that `Execute` papers over at runtime.

Inject output ports from `core/ports/output/`.

---

## Per-file shape

### `{prefix}_usecase.go`

Constructor, injected ports, and interface assertion.

```go
type UseCase struct {
	orgs output.OrganizationRepository
}

func NewUseCase(orgs output.OrganizationRepository) *UseCase {
	if orgs == nil {
		panic("get: organization repository is required")
	}
	return &UseCase{orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
```

### `{prefix}_command.go`

Inbound input. Embeds `UseCaseBaseCommand`.

```go
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
}
```

### `{prefix}_response.go`

Outbound result. Embeds `UseCaseBaseResponse`.

```go
type Response struct {
	interfaces.UseCaseBaseResponse
	Organization organization.Organization
}
```

### `{prefix}_execute.go`

Single exported method plus private orchestration on `*UseCase`.

```go
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf(
			"%w",
			orgcommand.ErrOrganizationIDRequired,
		)
	}

	org, err := u.orgs.GetByID(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}

	return Response{Organization: *org}, nil
}

func (u *UseCase) loadOrganization(ctx context.Context, id string) (organization.Organization, error) {
	// private orchestration on *UseCase — unexported methods only
}
```

Private methods on `*UseCase` stay in `{prefix}_execute.go`. Split into multiple unexported methods when it improves tests or readability; do not add extra root files or port-holding structs for that purpose.

### `{prefix}_test.go`

External test package. Exercises construction and `Execute`.

```go
package get_test

func TestExecute_ReturnsOrganization(t *testing.T) {
	uc := get.NewUseCase(mockOrgs)

	resp, err := uc.Execute(
		ctx,
		get.Command{OrganizationID: "org-1"},
	)

	// ...
}
```
