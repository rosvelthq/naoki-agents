# ナオキ — naoki-agents docs

## Contributing

| Document | Content |
|----------|---------|
| [Contribution rules](./contributing/README.md) | Branch naming, commits, and pull requests |

## MVP

| # | Documento | Contenido |
|---|-----------|-----------|
| 01 | [Product Overview](./mvp/01-product-overview.md) | Qué es ナオキ, naming, modelo de interacción (híbrido), usuarios, identidad multi-agent, alcance exacto del MVP (incluido vs excluido), principios de diseño |
| 02 | [Architecture](./mvp/02-architecture.md) | Arquitectura hexagonal, estructura canónica de directorios (con `usecases/` explícito dentro de `application/`), tabla de responsabilidades por capa, reglas de dependencia, adapters, flujo principal en diagrama |
| 03 | [Domain Model](./mvp/03-domain-model.md) | Entidades (Issue, Job, Agent, Tool) con campos tipados, estados de Job con diagrama de transiciones, value objects (IssueContext, Checkpoint, ExplorationNotes, ProblemSummary, SolutionPlan, ExecutionResult, VerificationResult), diagrama de relaciones, invariantes del dominio |
| 04 | [Agentic Pipeline](./mvp/04-agentic-pipeline.md) | Las 7 fases con modelo asignado, reglas por fase, diagrama de la máquina de estados, loop agéntico (AgentRunner) con diagrama, protocolo ReAct+JSON, límites configurables, manejo de errores, system prompts, manejo de contexto híbrido, persistencia de checkpoints |
| 05 | [Infrastructure & Operations](./mvp/05-infrastructure.md) | Job queue (SQLite, concurrencia, priorización, retries), workspace (worktree por issue, git workflow), issue sync (polling, permisos, re-encolamiento), event bus (eventos definidos, consumidores), tool system (nativas + MCP), configuración (env vars + JSON/YAML), deployment, observabilidad |
| 06 | [Open Decisions & Debt](./mvp/06-open-decisions.md) | 10 decisiones abiertas con ID referenciable (go.mod, ReAct format, system prompts, workspace config, Notion schema, context summarization, event bus vs logger, model selection, fallback, default limits), 4 items de deuda técnica (tool security, testing, sync, nombre comercial), tabla de trabajo futuro con prioridad |
