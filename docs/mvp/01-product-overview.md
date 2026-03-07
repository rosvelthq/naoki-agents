# 01 — Product Overview

## Nombre

**ナオキ** (naoki) es el nombre en clave del proyecto. El nombre comercial está pendiente de definir. El nombre anterior, *Codara*, fue descartado por conflicto de disponibilidad.

- **naoki-agents** (`n-agents`): el repositorio y módulo central. Contiene la lógica de agentes y automatización.
- **naoki (ecosistema)**: a futuro, incluirá capas de presentación (CLI, API, UI) que se construyen sobre `n-agents`.

## Qué es

naoki-agents es un sistema de agentes autónomos orientado a resolver trabajo de desarrollo de software. Su función principal es tomar issues de un issue tracker, analizarlos, planificar una solución, generar código y entregar el resultado como un PR o commit en un repositorio git.

También debe soportar interacción directa mediante prompts y solicitudes explícitas del usuario, no solo procesamiento automático de issues.

## Modelo de interacción

Híbrido:

1. **Automático**: el sistema hace polling del issue tracker, detecta issues asignados al agente, los prioriza por prioridad y cercanía al due date, y los procesa de forma autónoma.
2. **Directo**: el usuario puede enviar un prompt o solicitud explícita al agente para que ejecute una tarea específica.
3. **Devolutivo**: si un issue está mal definido o es ambiguo, el agente puede devolver la tarea, agregar un comentario en el tracker explicando qué falta, y quedar en espera hasta que el issue se actualice.

## Usuario objetivo

| Etapa | Usuario |
|-------|---------|
| MVP / validación | Uso propio (herramienta interna) |
| Corto plazo | Desarrolladores individuales |
| Mediano plazo | Equipos de desarrollo |
| Largo plazo | Empresas |

La arquitectura debe permitir este crecimiento desde el diseño, aunque el MVP solo necesita soportar uso individual.

## Identidad del agente

El sistema es **multi-agent por diseño**. Cada agente tiene una identidad propia (e.g. `naoki`) con su configuración y sus issues asignados. El MVP opera con una sola identidad, pero el modelo no debe cerrarse a una instancia única.

Los issues se asignan a un agente mediante un user ID en el tracker (e.g. campo `assignee = naoki`).

## Alcance del MVP

### Incluido

- Lógica agéntica completa: loop de ejecución multi-fase.
- Issue tracker: adaptador para Notion (lectura + comentarios).
- LLM: adaptador para DeepSeek.
- Tools: file system, git, shell.
- Job queue: SQLite.
- Workspace: git worktree por issue, creación de branches y PRs vía `gh`.
- Pipeline de 7 fases con modelos por rol (ligero, medio, pesado).
- Persistencia de checkpoints para resumir trabajo interrumpido.
- Configuración: env vars para secretos + JSON/YAML para config estructurada.
- Deployment: binario Go, ejecución local.
- Observabilidad: logging estructurado, tracking de tokens por job.

### Excluido del MVP

- UI (web, desktop, mobile).
- CLI como interfaz de usuario (posible adición temprana post-MVP).
- API HTTP/gRPC.
- Múltiples proveedores LLM activos simultáneamente (el diseño lo permite, la implementación no lo requiere).
- RAG o búsqueda semántica.
- Tool sandboxing (marcado como deuda técnica).
- Tests y linter como tools del agente (candidatos para inclusión temprana).
- Notion database schema definido.

## Principios de diseño

1. **Separación de inteligencia**: exploración barata, planificación razonada, implementación precisa. No lanzar todo al modelo pesado.
2. **Puertos y adaptadores**: cada integración externa es reemplazable sin tocar el core.
3. **Simplicidad primero**: no sobre-diseñar lo que no se necesita hoy. SQLite antes que Postgres. Channels antes que NATS. Binario antes que Docker.
4. **Autonomía con límites**: el agente opera solo, pero tiene presupuesto de tokens, timeouts por fase, máximos de iteración y retries acotados.
5. **Resumibilidad**: el trabajo interrumpido puede retomarse desde checkpoints, no se pierde ni se reinicia desde cero.
