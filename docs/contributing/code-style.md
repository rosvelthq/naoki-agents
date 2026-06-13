# Code style

Short rules. Keep diffs focused; match the surrounding file before reaching for new patterns.

## Comments

Default to **no comment**. The signature, the identifier, and the surrounding code are the documentation. A comment earns its place only when it carries information none of those carry.

### Write a comment when

- It explains *why*, not *what*. ("We drop the lock before calling the handler to avoid deadlocks if it calls back into the client.")
- It documents an invariant the type signature can't enforce. ("Excluded from the image hash"; "case-insensitive: parsers normalize before storing.")
- It names a workaround for a specific environment quirk or upstream bug. ("Lima VM has no `tuning` plugin → list omits it.")
- It points at a spec, RFC, plan step, or incident the reader needs to find. ("Spec: `.context/.naoki/NAOKIFILE.rules.md`", "see [reference/job-queue.md](../source/service/reference/job-queue.md)".)
- It documents a numeric choice. ("/24 gives 251 usable addresses; /16 supports 256 concurrent jobs.")
- It warns about a footgun. ("`Validate` does NOT check `Compiler` — domain stays provider-agnostic.")

### Don't write a comment when

- It restates the function or field name. (`// New returns a new Foo` on `func New() *Foo`.)
- It is a section banner. (`// --- helpers ---`, `// === Mock factories ===`.)
- It explains an obvious step. (`// increment counter` on `i++`.)
- It points at the current task, fix, or callers. ("Used by X", "added for the Y flow", "issue #123" — that belongs in the PR description and rots when the codebase moves on.)
- It is a TODO with no concrete actionable inside. (`// TODO: implement` on a stub. Either implement it or delete the stub.)

### Port comments are a special case

Files under `core/ports/input/` and `core/ports/output/` *are* the contract. Their godoc is the spec the adapters and use cases agree to. Hold a higher bar — write the why (idempotency rules, invariants, error classification) directly on the interface and method docs.

### Test comments

Tests usually don't need comments — table names, subtest names, and helper names should carry the intent. Where a test exists *because of* a specific past bug or non-obvious decision, a one-line "// build_image runs Validate first; a bad blob fails here without falling back to a draft" is gold.

## Naming

Application-layer layout (paths, file names, services) is defined in:

- [rules/usecases/](../source/service/rules/usecases/) — RUC-01..03
- [rules/services/](../source/service/rules/services/) — RSC-01..04

Summary for contributors:

- Use cases live at `core/application/usecases/{module}/{resources|capabilities}/{subject}/{usecase}/`. Pick `{module}` by who owns the initiating operation, not by delivery channel (e.g. ticket evaluation under `tickets/`, not `orchestrator/`).
- New use case packages use five `{prefix}_*.go` files (`{prefix}_command.go`, `{prefix}_execute.go`, `{prefix}_response.go`, `{prefix}_test.go`, `{prefix}_usecase.go`); see RUC-02.
- Services live at `core/application/services/{group}/{service}/`; see RSC-01.
- Legacy packages may still use `command.go`, `use_case.go`, etc. — do not expand that layout in new code; see `.context/.todo/use-case-naming-rework.md`.
- `Execute` returns `(Response, error)` with `Response` by value; embed `UseCaseBaseCommand` / `UseCaseBaseResponse` (RUC-03). Empty payload: `type Response struct{}` — not a bare `error` return.

## Structure

- Don't refactor unrelated code in the same diff.
- Don't pre-extract abstractions for hypothetical future code. Three similar lines is better than a premature interface.
- Validate at boundaries (HTTP / external API). Trust internal callers.
- Don't introduce backwards-compatibility shims for code only this PR touched.

## Git hygiene

See [branches.md](./branches.md), [commits.md](./commits.md), [pull-requests.md](./pull-requests.md).
