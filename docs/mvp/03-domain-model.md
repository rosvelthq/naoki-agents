# 03 — Domain Model

## Entidades

### Issue

Representación interna de un issue, independiente del tracker de origen.

| Campo | Tipo | Descripción |
|-------|------|-------------|
| `ID` | string | Identificador interno |
| `ExternalID` | string | ID en el tracker externo (e.g. Notion page ID) |
| `Title` | string | Título del issue |
| `Description` | string | Descripción completa |
| `Status` | IssueStatus | Estado actual en el tracker |
| `Priority` | Priority | Prioridad del issue |
| `DueDate` | *time.Time | Fecha límite (puede ser nil) |
| `Assignee` | string | ID del agente asignado (e.g. `naoki`) |
| `Comments` | []Comment | Historial de comentarios |
| `Source` | string | Origen del issue (e.g. `notion`) |

**Reglas de negocio:**
- Un issue solo es procesable si tiene assignee, título y descripción.
- La prioridad de procesamiento se calcula combinando `Priority` y `DueDate`.

### Job

Unidad de trabajo que el sistema procesa. Relación **1:1 con Issue** en el MVP.

| Campo | Tipo | Descripción |
|-------|------|-------------|
| `ID` | string | Identificador único del job |
| `IssueID` | string | Referencia al issue asociado |
| `Status` | JobStatus | Estado actual del job |
| `Phase` | PipelinePhase | Fase actual del pipeline |
| `Priority` | int | Prioridad calculada para la cola |
| `Checkpoint` | *Checkpoint | Último checkpoint persistido |
| `CreatedAt` | time.Time | Momento de creación |
| `StartedAt` | *time.Time | Momento de inicio de ejecución |
| `CompletedAt` | *time.Time | Momento de finalización |
| `Error` | *string | Último error registrado |
| `TokensUsed` | int64 | Tokens consumidos acumulados |
| `RetryCount` | int | Número de reintentos realizados |

#### JobStatus

```
pending ──→ running ──→ completed
               │
               ├──→ failed ──→ pending (retry automático)
               │
               ├──→ returned (ambigüedad, espera feedback)
               │
               └──→ cancelled
```

| Estado | Descripción |
|--------|-------------|
| `pending` | En cola, esperando ser procesado |
| `running` | En ejecución activa |
| `completed` | Finalizado con éxito (PR creado o cambios entregados) |
| `failed` | Falló tras agotar reintentos |
| `returned` | Devuelto por ambigüedad; se agregó comentario en el tracker pidiendo clarificación |
| `cancelled` | Cancelado manual o administrativamente |

**Transiciones:**
- `pending → running`: el worker toma el job de la cola.
- `running → completed`: pipeline finaliza con verificación exitosa.
- `running → failed`: error irrecuperable o reintentos agotados.
- `running → returned`: issue ambiguo, agente solicita feedback.
- `running → cancelled`: cancelación externa.
- `failed → pending`: retry automático (si no se agotó el máximo).
- `returned → pending`: polling detecta cambios en el issue que resuelven la ambigüedad.

### Agent

Identidad de un agente dentro del sistema.

| Campo | Tipo | Descripción |
|-------|------|-------------|
| `ID` | string | Identificador único (e.g. `naoki`) |
| `Config` | AgentConfig | Configuración específica del agente |

El sistema es multi-agent por diseño. El MVP opera con una sola identidad.

### Tool

Definición de una herramienta disponible para el agente.

| Campo | Tipo | Descripción |
|-------|------|-------------|
| `Name` | string | Nombre único de la tool |
| `Description` | string | Descripción para el LLM |
| `Parameters` | ParameterSchema | Schema de parámetros (JSON) |

**ToolRegistry**: registro centralizado de tools disponibles para una ejecución. Se construye con `RegistryBuilder`.

#### Tipos de tools

Las tools son **todas acciones que el agente puede invocar**. No hay distinción de "source" en la entidad; una tool es una tool.

**Tools de plataforma**: operan directamente sobre el workspace.
- `read_file`, `write_file`, `list_dir` (fs)
- `git_status`, `git_diff`, `git_commit` (git)
- `shell_exec` (shell)

**Tools de MCP**: operan sobre MCP servers externos. No son los MCP servers en sí, sino tools dedicadas para interactuar con ellos.
- Listar servers disponibles.
- Listar tools de un server.
- Llamar una tool de un server.
- Conectar / desconectar un server.

Un MCP server expone N capacidades, pero el agente accede a ellas a través de estas tools de MCP — no se registra cada capacidad del server como un tool individual en el registry.

## Value Objects / DTOs

### IssueContext

Representación estructurada del issue, producida en la fase de ingesta. Es el input principal del pipeline.

| Campo | Descripción |
|-------|-------------|
| `Objective` | Qué se quiere lograr |
| `Context` | Contexto del problema |
| `RelevantFiles` | Archivos mencionados o inferidos |
| `Constraints` | Restricciones explícitas |
| `RawIssue` | Referencia al Issue original |

### Checkpoint

Estado persistible de un job en un punto dado del pipeline.

| Campo | Descripción |
|-------|-------------|
| `Phase` | Fase actual |
| `PlanSnapshot` | Plan vigente (si existe) |
| `ProgressSummary` | Resumen estructurado del progreso |
| `KeyDecisions` | Decisiones importantes tomadas |
| `LastErrors` | Últimos errores relevantes |
| `ToolOutputs` | Outputs significativos de tools |
| `Timestamp` | Momento del checkpoint |

### ExplorationNotes

Producido en la fase de exploración.

| Campo | Descripción |
|-------|-------------|
| `RelevantFiles` | Archivos descubiertos como relevantes |
| `Dependencies` | Dependencias identificadas |
| `AffectedParts` | Partes del sistema afectadas |
| `Observations` | Notas generales de exploración |

### ProblemSummary

Producido en la fase de síntesis.

| Campo | Descripción |
|-------|-------------|
| `Summary` | Resumen del problema |
| `RootCauseHypothesis` | Hipótesis de causa raíz |
| `FilesInvolved` | Archivos implicados |
| `Constraints` | Restricciones descubiertas |

### SolutionPlan

Producido en la fase de planificación.

| Campo | Descripción |
|-------|-------------|
| `Steps` | Lista ordenada de pasos concretos |
| `FilesToModify` | Archivos a modificar |
| `FilesToCreate` | Archivos a crear |
| `TestStrategy` | Estrategia de verificación |

Cada paso debe ser **determinístico y verificable**.

### ExecutionResult

Resultado final de un job.

| Campo | Descripción |
|-------|-------------|
| `JobID` | Referencia al job |
| `Status` | Éxito, fallo, devuelto |
| `BranchName` | Branch creado |
| `PRUrl` | URL del PR (si se creó) |
| `TokensUsed` | Total de tokens consumidos |
| `PhasesCompleted` | Fases que se completaron |
| `Errors` | Errores encontrados |

### VerificationResult

Producido en la fase de verificación.

| Campo | Descripción |
|-------|-------------|
| `Passed` | bool |
| `Issues` | Lista de problemas encontrados |
| `Suggestions` | Sugerencias de corrección |

## Diagrama de relaciones

```
Agent (1) ──assigns──→ (N) Issue
                              │
                          1:1 │ MVP
                              ▼
                            Job
                              │
                         contains
                              ▼
                         Checkpoint
                              │
                    references artifacts
                     ┌────┬───┴───┬────┐
                     ▼    ▼       ▼    ▼
              IssueCtx  Plan  ExpNotes  ProbSum
```

## Invariantes del dominio

1. Un Job siempre referencia exactamente un Issue.
2. Un Issue solo puede tener un Job activo (`running` o `pending`) a la vez.
3. Un Job en estado `running` solo puede transicionar a `completed`, `failed`, `returned` o `cancelled`.
4. Un Job `returned` solo puede volver a `pending` si el issue subyacente cambió.
5. Los tokens consumidos nunca pueden exceder el budget configurado por job.
6. El retry count tiene un máximo configurable; al excederlo, el job pasa a `failed`.
