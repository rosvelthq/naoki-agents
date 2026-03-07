# 05 — Infrastructure & Operations

## Job Queue

### Tecnología

**SQLite** para el MVP. Elegido por simplicidad de deploy y cero dependencias externas. Migración futura posible a PostgreSQL (e.g. Supabase).

### Concurrencia

- **Default**: 3 jobs en paralelo (configurable).
- **Locker**: mecanismo de lock en SQLite para evitar que dos workers tomen el mismo job.

### Priorización

Los jobs se ordenan por:
1. **Prioridad** del issue (campo explícito).
2. **Cercanía al due date** (más urgente primero).

### Retries

- Los retries son **automáticos y configurables**.
- Cuando un job falla, transiciona a `failed`. Si no se agotó el máximo de reintentos, vuelve a `pending`.
- La cancelación es **manual** (cuando exista interfaz CLI/API).

## Workspace

### Concepto

Un workspace es un **repositorio git pre-configurado**, preferentemente alojado en GitHub. El repositorio no se clona por cada issue; ya debe existir localmente.

### Aislamiento por issue

Se usa **git worktree** para crear un directorio de trabajo aislado por cada issue/job. Esto permite:
- Trabajo concurrente en múltiples issues sin conflicto.
- Branches independientes por issue.
- Limpieza posterior sin afectar el repo principal.

### Git workflow

1. Se crea un worktree para el issue.
2. Se crea una branch automáticamente.
3. El agente trabaja en el worktree.
4. Al completar, se crea un PR en GitHub vía `gh` CLI.
5. El worktree se limpia.

### Configuración del workspace

Se necesita una configuración explícita por workspace/proyecto. Probablemente un archivo JSON con:

| Campo | Descripción |
|-------|-------------|
| Directorio local | Path al repo git local |
| Repositorio remoto | URL o identificador del repo en GitHub |
| Proyecto / dashboard | Referencia al issue tracker asociado |
| Configuración adicional | Convenciones del proyecto, stack, etc. |

> **Decisión abierta**: el schema exacto de esta configuración no está definido. Ver [06-open-decisions.md](./06-open-decisions.md#workspace-config).

## Issue Sync

### Mecanismo

**Polling** desde Notion. El use case `sync_issues` consulta periódicamente el tracker por issues asignados al agente.

### Permisos

| Operación | Permitida |
|-----------|-----------|
| Leer issues | Sí |
| Observar estado | Sí |
| Agregar comentarios | Sí |
| Modificar campos del issue | No (MVP) |

### Re-encolamiento de issues "returned"

Cuando un job está en estado `returned`:
1. El agente ya agregó un comentario en Notion explicando qué falta.
2. El polling sigue observando el issue.
3. Si detecta cambios relevantes (nuevos comentarios, descripción actualizada), re-encola el issue automáticamente.

## Event Bus

### Tecnología

**Go channels** para el MVP. In-process, sin dependencia externa.

### Alternativa considerada

Si el único consumidor es logging/observabilidad, podría reemplazarse por hooks o un logger estructurado en lugar de un event bus formal. La decisión depende de si aparecen consumidores adicionales.

### Eventos definidos

| Evento | Momento |
|--------|---------|
| `job_queued` | Job entra a la cola |
| `job_started` | Worker toma el job |
| `job_completed` | Job finaliza con éxito |
| `job_failed` | Job falla |
| `job_returned` | Job devuelto por ambigüedad |
| `step_started` | Inicia una fase del pipeline |
| `step_completed` | Completa una fase del pipeline |
| `tool_called` | Se invoca una tool |
| `tool_succeeded` | Tool retorna con éxito |
| `tool_failed` | Tool falla |
| `llm_called` | Se hace request al LLM |
| `retry_scheduled` | Se programa un retry |

### Consumidores (MVP)

- **Logging estructurado**: registrar flujo de ejecución.
- **Trazabilidad**: poder reconstruir qué pasó en un job.
- **Métricas internas**: tokens consumidos, duración de fases, frecuencia de errores.

## Tool System

### Tools de plataforma

Operan directamente sobre el workspace del agente.

| Categoría | Tool | Descripción | Parámetros clave |
|-----------|------|-------------|------------------|
| FS | `read_file` | Leer contenido de un archivo, opcionalmente un rango de líneas | `path`, `start_line`, `end_line` |
| FS | `write_file` | Escribir contenido a un archivo (crea directorios padre si no existen) | `path`, `content` |
| FS | `edit_file` | Reemplazar un string por otro dentro de un archivo | `path`, `old_string`, `new_string`, `replace_all` |
| FS | `list_directory` | Listar árbol de directorio con profundidad configurable | `path`, `depth` |
| FS | `search_files` | Buscar contenido por regex en archivos (ripgrep si disponible) | `pattern`, `path`, `include` |
| FS | `find_files` | Buscar archivos por patrón glob | `pattern`, `path` |
| Git | `git_status` | Estado del repositorio (short + branch) | `path` |
| Git | `git_diff` | Diff de cambios (staged, contra ref, por archivo) | `path`, `staged`, `ref`, `file_path` |
| Git | `git_commit` | Stagear archivos y commitear | `message`, `path`, `file_paths` |
| Git | `git_log` | Historial de commits | `path`, `count`, `oneline`, `ref`, `file_path` |
| Git | `git_checkout` | Cambiar de branch o crear una nueva | `branch`, `path`, `create` |
| Git | `git_branch` | Listar branches | `path`, `all` |
| Shell | `shell_exec` | Ejecutar comando directo sobre el shell de la plataforma. El LLM debe conocer el SO del host para generar comandos compatibles. | `command`, `path` |

### Tools de MCP

El agente interactúa con MCP servers a través de **tools dedicadas**, no registrando cada capacidad del server como tool individual. Un MCP server no es un tool; las tools de MCP son la interfaz del agente para operar con ellos.

| Tool | Descripción |
|------|-------------|
| Listar servers | Ver qué MCP servers están disponibles y su estado |
| Listar tools de un server | Obtener las capacidades que expone un server |
| Llamar tool de un server | Invocar una capacidad específica de un server |
| Conectar / desconectar server | Gestionar el ciclo de vida de la conexión |

El adapter `mcpbeta/` gestiona las conexiones a MCP servers. Configuración por servidor:

```json
{
  "mcpServers": {
    "<server_name>": {
      "command": "<runtime_or_executable>",
      "args": ["<entrypoint_or_arguments>"],
      "transport?": "<transport_protocol>",
      "timeout?": "<connection_timeout_ms>",
      "env?": {
        "<ENV_VAR>": "<value>"
      },
      "disabled": "<true|false>"
    }
  }
}
```

### Seguridad de tools

> **Deuda técnica importante.** El modelo actual es **trust-by-default**: el agente puede ejecutar cualquier comando sin restricciones. Esto es útil para avanzar rápido pero es un riesgo real.
>
> Pendiente de diseñar:
> - Restricciones por comando.
> - Sandboxing opcional.
> - Allowlist / denylist.
> - Ejecución aislada.
>
> Ver [06-open-decisions.md](./06-open-decisions.md#tool-security).

## Configuración

### Responsabilidad

Toda lectura de configuración ocurre **exclusivamente en la capa de presentación** (`src/presentation/`). Ningún adapter, service, use case o entidad de dominio lee variables de entorno ni abre archivos de config directamente. Los valores se reciben como parámetros inyectados vía constructor.

Ver [02-architecture.md — Presentation layer](./02-architecture.md) para las reglas completas.

### Estrategia

| Tipo | Mecanismo | Ejemplos |
|------|-----------|----------|
| Secretos y parámetros sensibles | Variables de entorno | API keys de LLM, tokens de Notion |
| Configuración estructurada del sistema | JSON o YAML | Tiers de modelo, límites del loop, concurrencia |
| Configuración de workspaces/proyectos | JSON o YAML | Path del repo, tracker asociado, convenciones |

No se usa SQL para persistir configuración en el MVP.

### Parámetros configurables conocidos

| Parámetro | Descripción |
|-----------|-------------|
| Modelo por fase/tier | Qué modelo/proveedor usar por tier (ligero, mediano, pesado) |
| Max iteraciones por loop | Límite de ciclos del agent runner por fase |
| Max retries por tool | Reintentos de tool (default: 2) |
| Max retries por job | Reintentos de job antes de marcar como failed |
| Concurrencia de jobs | Cuántos jobs en paralelo (default: 3) |
| Token budget por job | Máximo de tokens por job |
| Timeouts | Por llamada LLM, por tool, por fase, global por job |
| Polling interval | Frecuencia de sync de issues |
| Agent identity | ID del agente (e.g. `naoki`) |

## Deployment

### MVP

- **Binario Go** compilado.
- Ejecución local en la máquina del desarrollador.
- Sin contenedores ni orquestación.

### Futuro

- CLI como primera interfaz de usuario.
- API HTTP posible para integraciones.
- Docker para deploy en servidores.

## Observabilidad

### Token tracking

- Se registra el consumo de tokens por cada llamada LLM.
- Se acumula por job.
- Disponible para logging y análisis de costo.

### Logging

- Estructurado (JSON preferido).
- Correlacionado por job ID.
- Incluye fase, tool calls, errores, decisiones.

### Métricas (MVP básico)

- Tokens consumidos por job.
- Duración por fase.
- Tasa de éxito/fallo.
- Frecuencia de retries.
