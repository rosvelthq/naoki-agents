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

- Use cases live under `core/application/usecases/<domain>/<verb>/`. The domain is the concept being acted on (`tickets/evaluation/`, `workspace/evaluate_repo/`), not the delivery channel (`orchestrator/...` is wrong if the domain is "evaluating a ticket").
- Each use case package has exactly: `command.go`, `response.go`, `use_case.go`, `use_case_test.go`. The struct is `UseCase`. The constructor is `NewUseCase`. The method is `Execute(ctx, cmd) (*Response, error)` or `(Response, error)` consistently within the package.
- Empty `Response` is `type Response struct{}`. Don't replace it with a bare `error` return — the call shape stays uniform across the codebase.

## Structure

- Don't refactor unrelated code in the same diff.
- Don't pre-extract abstractions for hypothetical future code. Three similar lines is better than a premature interface.
- Validate at boundaries (HTTP / external API). Trust internal callers.
- Don't introduce backwards-compatibility shims for code only this PR touched.

## Git hygiene

See [branches.md](./branches.md), [commits.md](./commits.md), [pull-requests.md](./pull-requests.md).
