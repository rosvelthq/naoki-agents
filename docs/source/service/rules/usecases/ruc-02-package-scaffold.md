# [RUC-02] Package scaffold

File layout, `{prefix}` naming, and boundaries for every use case leaf package.

Placement: [RUC-01] Module tree. Per-file code shape: [RUC-03] Code shape.

---

## Applicability

Every leaf package `{usecase}/` on a path defined by [RUC-01]. Go package name **MUST** equal `{usecase}`.

`library/` rules also apply to optional packages at `{usecase}/library/`.

---

## Directives

### Root layout

Every leaf **MUST** contain exactly five root `.go` files sharing one `{prefix}`:

```txt
{prefix}_command.go
{prefix}_execute.go
{prefix}_response.go
{prefix}_test.go
{prefix}_usecase.go
```

Optional `library/` only. No other root `.go` files or root subdirectories.

The fixed five-file root is intentional: uniform navigation and review over splitting orchestration into extra root files.

### Prefix naming

`{prefix}` **MUST** be derived from the package path and identify the operation when read as a filename.

There are exactly two prefix shapes. Apply the first matching rule:

1. Complete operation name
2. Verb and subject

**MUST NOT** use an ad hoc prefix. Extend this rule before introducing a new pattern.

#### Complete operation name

When `{usecase}` already names the complete operation and is not a generic verb: `{prefix}` = `{usecase}` (e.g. `signin`, `signup`).

#### Verb and subject

When `{usecase}` is a generic verb: `{prefix}` = `{verb}_{subject_token}`.

`{subject_token}` **MUST** be derived from the `{subject}` segment of the leaf path ([RUC-01]):

| `{subject}` kind | `{subject_token}` |
| ---------------- | ----------------- |
| Plural resource entity or plural capability label | Singular form (`organizations` → `organization`, `invites` → `invite`, `webhooks` → `webhook`) |
| Capability area (noun or noun phrase, not plural) | The `{subject}` segment unchanged (`evaluation`, `execution`, `otp`, …) |

When `{usecase}` is `list`: `{prefix}` = `list_{subject}` (plural `{subject}` from the path).

Derive `{prefix}` only from the leaf path ([RUC-01]). When rule 1 or rule 2 applies, use that result as-is. Do not extend the prefix to avoid filename collisions between unrelated leaves.

| Path suffix                                      | Prefix                  |
| ------------------------------------------------ | ----------------------- |
| `…/resources/organizations/get/`                 | `get_organization`      |
| `…/resources/organizations/list/`              | `list_organizations`    |
| `…/resources/members/list/`                      | `list_members`          |
| `…/resources/invites/create/`                    | `create_invite`         |
| `…/capabilities/invites/accept/`               | `accept_invite`         |
| `…/capabilities/otp/send/`                     | `send_otp`              |
| `…/capabilities/otp/verify/`                     | `verify_otp`            |
| `…/capabilities/ticketsevaluation/process/`           | `process_ticketsevaluation`    |
| `…/capabilities/ticketsevaluation/apply/`             | `apply_ticketsevaluation`      |
| `…/capabilities/ticketsevaluation/publish/`           | `publish_ticketsevaluation`    |
| `…/capabilities/codereview/apply/`               | `apply_codereview`      |
| `…/capabilities/decomposition/process/`          | `process_decomposition` |
| `…/capabilities/ticketsexecution/process/`            | `process_ticketsexecution`     |
| `…/capabilities/ticketsexecution/apply/`                | `apply_ticketsexecution`       |
| `…/capabilities/ticketsexecution/publish/`              | `publish_ticketsexecution`     |
| `…/capabilities/webhooks/push/`                  | `push_webhook`          |

### `library/` boundary

Scope: only `library/` **inside a use case leaf package**. This section does not govern `core/application/library/`.

| Belongs in `library/`            | Does not belong in `library/`      |
| -------------------------------- | ---------------------------------- |
| Pure functions, explicit I/O     | Injected ports                     |
| Shared types with no I/O         | Orchestration entry points         |
| Stateless mechanics              | `Run`, `Execute`, or equivalent    |
| Logic reusable without `UseCase` | Logic requiring `UseCase` fields   |

Port-dependent logic **MUST** stay as private methods on `*UseCase` in `{prefix}_execute.go`.

Use case packages **MAY** import `library/`. `library/` **MUST NOT** import use case leaf packages.

`helpers/` **MUST NOT** be used.

A large `{prefix}_execute.go` is not, by itself, a reason for extra root files or port-dependent `library/` code.

### Dependency boundaries

* Use case packages **MUST NOT** import adapters.
* Use cases **MUST NOT** call other use cases directly.
* Shared multi-entry-point orchestration **MUST** live in `core/application/services/` and **MUST** be injected as `interfaces.{Service}Service`. Use case packages **MUST NOT** import `services/{group}/{service}/` except in tests ([RSC-03] Caller dependency rule).
* Pure mechanics shared by sibling leaves **MAY** live in `{subject}/library/` only as the last resort defined in [RUC-01] Support packages.

---

## Forbidden layouts

* Generic root filenames (`command.go`, `execute.go`, `use_case.go`, …).
* Extra root `.go` files beyond the five canonical names (e.g. `preflight.go`).
* Port-dependent orchestration in `library/` (e.g. struct with repository fields and `Run()`).
