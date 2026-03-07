# 06 — Open Decisions & Technical Debt

Este documento recopila el estado real de cada decisión del sistema: qué está cerrado, qué tiene dirección pero falta especificación, y qué está genuinamente abierto. Cada item tiene un ID de referencia para que otros documentos puedan enlazarlo.

---

## Resumen de estado

| ID | Tema | Nivel | Estado |
|----|------|-------|--------|
| go-mod-strategy | Estrategia de módulos Go | Decidido | Cerrado |
| react-json-format | Protocolo tool calling | Dirección decidida, contrato pendiente | Abierto |
| system-prompts | Prompts por fase | Arquitectura decidida, contenido pendiente | Abierto |
| workspace-config | Config de workspace | Concepto claro, schema pendiente | Abierto |
| notion-database-schema | Schema de Notion | Modelo interno definido, contrato externo pendiente | Abierto |
| context-summarization | Resumen de contexto | Estrategia decidida, mecanismo pendiente | Abierto |
| event-bus-vs-logger | Event bus vs logger | Dirección clara | Casi cerrado |
| model-selection-logic | Selección de modelo | MVP estático, dinámico futuro | Parcial |
| fallback-strategy | Fallback entre proveedores | Capacidad de diseño, MVP sin fallback | Parcial |
| default-limits | Límites operativos | Sin valores definidos | Abierto |
| tool-security | Seguridad de tools | Trust-by-default, deuda aceptada | Deuda |
| testing-strategy | Estrategia de testing | No existe | Deuda |
| sync-limitations | Sync con Notion | Limitado, aceptado para MVP | Deuda |
| commercial-name | Nombre comercial | Pendiente | Abierto |

---

## Decisiones cerradas

### go-mod-strategy — CERRADO

**Estrategia de go.mod: múltiple por capa y adapter.**

Un `go.work` en la raíz como workspace de Go, con módulos separados por fronteras de responsabilidad:

| Módulo | go.mod |
|--------|--------|
| Core completo (domain, ports, application) | `src/core/go.mod` |
| Cada adapter | `src/adapters/{port}/{provider}/go.mod` |
| Cada servicio de infrastructure | `src/infrastructure/{service}/go.mod` (ej. `sqlite`, `notion`) |
| Cada presentation layer | `src/presentation/{entry}/go.mod` |

Referencia validada contra el POC `codara-agents`, que usa este mismo patrón. Documentado en [02-architecture.md](./02-architecture.md).

---

### event-bus-vs-logger — CASI CERRADO

**Dirección**: empezar con **logger estructurado** con hooks. Migrar a event bus formal (Go channels) solo si aparecen consumidores reales más allá de observabilidad.

**Lo único que podría reabrir esto**: que aparezca un caso de uso concreto que necesite suscripción a eventos (e.g. UI reactiva, webhooks salientes). Para el MVP no se espera.

Eventos operativos definidos en [05-infrastructure.md](./05-infrastructure.md).

---

## Decisiones con dirección, pendientes de especificación

Estas tienen una decisión arquitectónica tomada pero les falta el diseño concreto para implementar.

### react-json-format

**Decidido**: ReAct + JSON como protocolo de tool calling. Ref: [04-agentic-pipeline.md](./04-agentic-pipeline.md).

**Pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| Schema del request (e.g. `{"action": "...", "action_input": {...}}`) | No definido |
| Schema del response de tool al LLM | No definido |
| Representación de errores de tool en JSON | No definido |
| ¿Function calling nativo del proveedor o parseo de texto libre? | No decidido |

**Impacto:** afecta `llm_client`, `tool_provider`, `agent_runner` y todos los system prompts.

---

### system-prompts

**Decidido**: cada fase tiene un prompt base compartido + prompt específico por fase. Ref: [04-agentic-pipeline.md](./04-agentic-pipeline.md).

**Pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| Contenido concreto de cada prompt | No escrito |
| Formato de inyección de contexto (IssueContext, ExplorationNotes, etc.) | No definido |
| Estructura del resumen de progreso para retomar fases | No definido |
| Inyección de info del SO del host (requerido por `shell_exec`) | No definido |

---

### workspace-config

**Decidido**: debe existir un archivo de configuración (probablemente JSON) por workspace. Ref: [05-infrastructure.md](./05-infrastructure.md).

Campos conceptuales conocidos:
- Directorio local del repo.
- Repositorio remoto en GitHub.
- Proyecto / dashboard de issues asociado.
- Convenciones del proyecto (stack, lenguaje, patrones).

**Pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| Schema concreto del archivo | No definido |
| ¿Dónde vive? ¿En el repo del proyecto o en config de naoki? | No decidido |
| Cómo se registran múltiples workspaces | No definido |

---

### notion-database-schema

**Decidido**: modelo interno de Issue con campos mínimos. Ref: [03-domain-model.md](./03-domain-model.md).

Campos internos definidos: título, descripción, estado, prioridad, due date, assignee, comentarios, ID externo.

**Pendiente:**

| Pregunta | Estado |
|----------|--------|
| Schema concreto de la DB en Notion | No diseñado |
| Mapeo: property de Notion → campo interno | No definido |
| Investigación de la API de Notion | No realizada |

---

### context-summarization

**Decidido**: enfoque híbrido — conservar iteraciones recientes intactas, resumir progreso previo, preservar artefactos. Ref: [04-agentic-pipeline.md](./04-agentic-pipeline.md).

**Pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| ¿Quién genera el resumen? ¿LLM dedicado o reglas heurísticas? | No decidido |
| ¿Cuántas iteraciones se conservan antes de resumir? | No definido |
| ¿Qué umbral de tokens dispara la compresión? | No definido |

---

### model-selection-logic

**Decidido para MVP**: configuración **estática por fase**. Cada fase tiene un tier de modelo asignado (ligero, mediano, pesado). Ref: [04-agentic-pipeline.md](./04-agentic-pipeline.md).

**Post-MVP — pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| ¿Cómo se mide complejidad de un issue? | No definido |
| ¿Quién decide la elevación de tier? | No definido |
| ¿Hay override manual? | No definido |

Para el MVP: **no se necesita selección dinámica**. Configuración estática es suficiente.

---

### fallback-strategy

**Decidido**: debe existir fallback como capacidad de diseño. El MVP puede funcionar **sin fallback activo** (un solo proveedor).

**Post-MVP — pendiente de diseño:**

| Pregunta | Estado |
|----------|--------|
| Cadena concreta de fallback (ej. DeepSeek → OpenAI) | No definida |
| ¿Se configura por tier o globalmente? | No decidido |
| ¿Es transparente o requiere re-prompting? | No decidido |

---

## Decisiones completamente abiertas

### default-limits

**Valores por defecto de límites operativos.**

Ningún valor está definido todavía:

| Parámetro | Valor por defecto |
|-----------|-------------------|
| Max iteraciones del loop por fase | ? |
| Token budget por job | ? |
| Timeout por llamada LLM | ? |
| Timeout por ejecución de tool | ? |
| Timeout por fase | ? |
| Timeout global por job | ? |
| Polling interval de sync | ? |
| Max retries por job | ? |
| Max retries por tool call | 2 (único valor definido) |
| Concurrencia de jobs | 3 (único valor definido) |

**Estado**: se definirán durante implementación basándose en experimentación. Los dos valores conocidos vienen de las respuestas de diseño.

---

### commercial-name

`ナオキ` es nombre en clave. El nombre comercial no está decidido. No bloquea desarrollo pero afecta branding, documentación pública y dominios.

---

## Deuda técnica declarada

### tool-security — PRIORIDAD ALTA

**Estado actual**: trust-by-default. El agente puede ejecutar cualquier comando shell sin restricciones, incluyendo operaciones destructivas como `rm -rf`. Sin aislamiento entre workspace del agente y sistema host.

**Riesgos:**
- Eliminación accidental de archivos.
- Ejecución de comandos maliciosos si el LLM es engañado.
- Sin aislamiento host/workspace.

**Pendiente:**
- Restricciones por tipo de comando.
- Allowlist / denylist.
- Sandboxing opcional.
- Ejecución aislada.
- Confirmación humana para operaciones destructivas.

**Decisión**: no bloquea MVP. Debe resolverse antes de uso por equipos o producción.

---

### testing-strategy

**No existe estrategia de testing.**

No está definido:
- Cómo testear use cases y services.
- Tests de integración para adapters.
- Si los prompts se testean de alguna forma.
- Cobertura mínima esperada.

---

### sync-limitations

**Sync con Notion es limitado y unidireccional.** Esto es una decisión aceptada, no un vacío.

El agente puede: leer issues, agregar comentarios.

El agente **no** puede: cambiar estado, mover entre columnas/boards, actualizar campos.

**Consecuencia**: el estado del job y el estado del issue en Notion pueden divergir. No hay mecanismo de reconciliación. Sync bidireccional es trabajo futuro.

---

## Trabajo futuro (post-MVP)

| Item | Descripción | Prioridad estimada |
|------|-------------|--------------------|
| CLI | Interfaz de línea de comandos para interacción directa | Alta |
| Tests/Linter como tools | Agregar ejecución de tests y linting al set de tools | Alta |
| Múltiples proveedores LLM | Activar OpenAI, Anthropic como proveedores adicionales | Media |
| Tool sandboxing | Restricciones de ejecución para tools | Alta (seguridad) |
| Sync bidireccional | Actualizar estado de issues en Notion | Media |
| RAG | Búsqueda semántica en codebases grandes | Media |
| API HTTP | Capa de presentación para integraciones | Media |
| PostgreSQL | Migrar job queue de SQLite a Postgres | Baja (cuando escale) |
| Webhooks | Reemplazar polling por webhooks en el tracker | Baja |
| Más issue trackers | GitHub Issues, Linear, Jira | Media |
| UI Web | Dashboard de jobs, métricas, configuración | Baja |
| Child jobs | Descomposición de issues complejos en sub-jobs | Baja |
