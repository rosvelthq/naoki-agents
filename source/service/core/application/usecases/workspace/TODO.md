# Workspace module — retirement (P-WS-01)

Transitional RUC-01/02 layout only. **End state: eliminate `usecases/workspace/`.**

Most leaves under `capabilities/` are internal pipeline steps (usecase→usecase), not inbound use cases. Only `naokifile/evaluation` has a worker entry point today.

- [ ] Extract pipeline steps to `services/workspace/*` (evaluate, finalize, build, smoke, bootstrap, shellsteps, run, commit, persist)
- [ ] Re-home inbound `NAOKIFILE_EVALUATION` outside this module (vcs or dedicated job leaf)
- [ ] Keep `services/workspace` (Resolve) as the durable workspace contract; drop duplicate UC wrappers
- [ ] Update workers, bootstrap, tickets, vcs call sites to services (no usecase→usecase)
- [ ] Delete empty `usecases/workspace/` tree when all leaves are gone

See L-UC-06 and `.context/.state/memory/topical/pendings.md` (P-WS-01).
