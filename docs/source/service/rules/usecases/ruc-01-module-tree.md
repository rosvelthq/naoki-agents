# [RUC-01] Module tree

Defines where inbound use case packages live under `core/application/usecases/`: domain ownership, required depth, and `resources/` vs `capabilities/` classification.

Package files, `{prefix}` naming, and code shape: [RUC-02] Package scaffold, [RUC-03] Code shape.

---

## Applicability

Every inbound use case leaf package — the deepest `{usecase}/` segment under `core/application/usecases/{module}/`. Optional support packages at `{subject}/library/` ([Support packages](#support-packages)) are also in scope for path rules only. File contents are out of scope.

---

## Directives

### Domain modules

| Module          | DB table prefix |
| --------------- | --------------- |
| `identity`      | `idn_`          |
| `organizations` | `org_`          |
| `projects`      | `prj_`          |
| `tickets`       | `tkt_`          |
| `vcs`           | `vcs_`          |
| `workspace`     | `wsp_`          |
| `orchestrator`  | `orc_`          |
| `threads`       | `thr_`          |
| `billing`       | `bil_`          |
| `chat`          | *(legacy UC tree under `usecases/chat/`; storage `thr_*` — move to `threads/`)* |

A use case **MUST** live under the module that owns the initiating business operation.

A use case package **MUST NOT** be created outside the modules listed above.

Cross-module interaction does not change ownership.

### Required path

Exactly four segments below `core/application/usecases/`:

```txt
core/application/usecases/{module}/{classification}/{subject}/{usecase}/
```

| Segment            | Requirement                            |
| ------------------ | -------------------------------------- |
| `{module}`         | One of the permitted domain modules    |
| `{classification}` | Exactly `resources` or `capabilities`  |
| `{subject}`        | Entity, sub-entity, or capability area |
| `{usecase}`        | Concrete operation or intent           |

A module containing use cases **MUST** contain a `resources/` folder, a `capabilities/` folder, or both.

A use case leaf **MUST NOT** appear above or below this depth, omit `{classification}` or `{subject}`, sit directly under `{module}/`, or use a second-level folder name other than `resources` or `capabilities`.

### Subject naming

Resource subjects **MUST** use the plural entity or sub-entity name (`organizations`, `members`, `invites`).

Capability subjects **MUST** use the established noun or noun phrase for the area (`authentication`, `otp`, `webhooks`, `execution`).

A subject **MUST NOT** use a singular name when a natural plural exists. Sibling use cases for the same area **MUST** share the same `{subject}` folder.

### Use case naming

The `{usecase}` segment **MUST** describe a concrete operation or intent — typically a concise verb or action (`create`, `get`, `list`, `signin`, `verify`, `accept`, `process`).

A `{usecase}` name **MUST NOT** introduce another grouping level.

### Classification

| Folder           | Primary outcome                                                                 |
| ---------------- | ------------------------------------------------------------------------------- |
| `resources/`     | CRUD or representation of one named entity or sub-entity                        |
| `capabilities/`  | Flow, event handler, pipeline phase, or coordinated transaction whose meaning is lost if framed as a single-entity operation |

A capability may read or mutate entities. Entity count alone **MUST NOT** determine classification.

When both framings apply, classify by the **primary business outcome**, not authentication mechanism or internal entity writes.

| Outcome                                      | Placement                         | Example suffix              |
| -------------------------------------------- | --------------------------------- | --------------------------- |
| Create or modify an invite                   | `resources/invites/{usecase}/`    | `create/`                   |
| Represent an invite                          | `resources/invites/{usecase}/`    | `preview/`                  |
| Complete the invite-acceptance flow          | `capabilities/invites/{usecase}/` | `accept/`                   |

Procedure:

1. Identify the owning module and `{subject}`.
2. Decide whether the primary outcome is an entity operation or a flow/process/pipeline.
3. When both apply, use the precedence rule above. Do not classify from the verb alone.

### Inbound webhooks

```txt
{module}/capabilities/webhooks/{event}/
```

No top-level `webhooks` module and no extra grouping layer (e.g. `…/webhooks/github/push/` is forbidden).

Example: `vcs/capabilities/webhooks/push/`.

### Ticket job pipeline phases

Multi-step ticket job pipelines are capabilities. Each phase is a leaf at:

```txt
tickets/capabilities/{pipeline}/{usecase}/
```

`{pipeline}` names the pipeline area; `{usecase}` names the phase (`process`, `apply`, `publish`, …).

Examples:

- `tickets/capabilities/ticketsevaluation/process/`
- `tickets/capabilities/ticketsexecution/apply/`

### Support packages

A support package **MAY** exist at:

```txt
{module}/{classification}/{subject}/library/
```

This is **not** a use case leaf. It is the **last resort** for port-free mechanics shared by multiple sibling leaves under the same `{subject}` when neither of these suffices:

1. `{usecase}/library/` inside one leaf ([RUC-02])
2. `core/application/library/` for mechanics shared across application areas

Prefer (1), then (2), then `{subject}/library/`. Do not create `{subject}/library/` by default.

A `{subject}/library/` package **MUST NOT** hold injected ports, orchestration entry points, or `Execute`-equivalent APIs. Leaf packages under the same `{subject}/` **MAY** import it.
