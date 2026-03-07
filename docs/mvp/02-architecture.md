# 02 — Architecture

## Enfoque

Arquitectura hexagonal (ports & adapters) en Go. El objetivo es aislar la lógica de negocio y agéntica de los detalles de infraestructura, permitiendo reemplazar proveedores de LLM, issue trackers, job queues y herramientas sin modificar el core.

## Estructura de directorios

Basada en el scaffold vigente, con el ajuste de incluir `usecases/` explícitamente dentro de `application/`:

```
src/
  core/
    domain/
      agent/
      issue/
      job/
      tool/
    ports/
    application/
      usecases/
      services/
      workers/
      dto/
  infrastructure/
    sqlite/
    notion/
  adapters/
    llmclient/deepseek/
    issuetracker/notion/
    jobqueue/sqlite/
    toolprovider/platform/
    toolprovider/mcpbeta/
  presentation/
    worker/
```

### `src/presentation/` — Presentation layer

Entry point(s) de la aplicación. Cada subdirectorio es un modo de ejecución con su propio `go.mod`. Es la **única capa** que:

1. **Lee configuración**: variables de entorno, archivos JSON/YAML, flags CLI.
2. **Instancia adapters**: crea las implementaciones concretas de cada puerto.
3. **Hace dependency injection**: conecta adapters con use cases, services y workers.
4. **Arranca el sistema**: inicia workers, polling, y cualquier proceso de fondo.

Ninguna otra capa del sistema debe leer variables de entorno ni resolver dependencias. Todo se recibe por constructor injection.

| Entry point | Descripción |
|-------------|-------------|
| `worker/` | Proceso de fondo que consume issues y ejecuta el pipeline. MVP. |

A futuro pueden aparecer otros entry points (e.g. `cli/`, `api/`), cada uno con su propio `go.mod` y su propio wiring.

**Regla**: si un adapter, service o use case necesita un valor de configuración, lo recibe como parámetro en su constructor — nunca lo lee directamente del entorno.

### `core/domain/`

Entidades, value objects y reglas de negocio puras. No depende de nada externo.

| Paquete | Contenido |
|---------|-----------|
| `agent/` | Identidad del agente, task, result |
| `issue/` | Modelo de issue independiente del tracker |
| `job/` | Job, estados, prioridad |
| `tool/` | Definición de tool, registry, builder |

### `core/ports/`

Interfaces (contratos) hacia sistemas externos. Dependen solo de tipos del dominio.

| Puerto | Responsabilidad |
|--------|----------------|
| `llm_client.go` | Enviar prompts, recibir respuestas, tool calling |
| `issue_tracker.go` | Leer issues, agregar comentarios |
| `job_queue.go` | Encolar, desencolar, actualizar estado de jobs |
| `tool_provider.go` | Registrar y ejecutar tools |
| `workspace_manager.go` | Gestionar worktrees, branches, PRs |
| `event_bus.go` | Emitir y suscribirse a eventos operativos |

### `core/application/usecases/`

Puntos de entrada del sistema. Representan "qué acciones expone el sistema". Orquestan puertos y servicios.

| Use case | Descripción |
|----------|-------------|
| `process_issue.go` | Toma un issue y ejecuta el pipeline completo |
| `sync_issues.go` | Sincroniza issues desde el tracker externo |
| `retry_job.go` | Re-encola un job fallido |
| `cancel_job.go` | Cancela un job en ejecución o pendiente |

### `core/application/services/`

Lógica de orquestación y coordinación interna. No son entry points, sino piezas que los use cases utilizan.

| Servicio | Descripción |
|----------|-------------|
| `agent_runner.go` | Ejecuta el loop agéntico (ciclo prompt → response → tool → feedback) |
| `issue_context_builder.go` | Construye el IssueContext estructurado a partir de un issue |
| `work_planner.go` | Genera el plan de solución |
| `result_collector.go` | Recopila y estructura los resultados de ejecución |

### `core/application/workers/`

Procesos de fondo que consumen trabajo de la cola.

| Worker | Descripción |
|--------|-------------|
| `issue_worker.go` | Consume jobs de la cola y delega a `process_issue` |

### `core/application/dto/`

Modelos de entrada/salida para use cases y servicios. No son entidades de dominio.

| DTO | Descripción |
|-----|-------------|
| `issue_context.go` | Representación estructurada del issue para el pipeline |
| `execution_result.go` | Resultado final de una ejecución |

## Adapters

Implementaciones concretas de los puertos.

```
adapters/
  llmclient/
    deepseek/
      api.go
      client.go
      mapper.go
      config.go
  issuetracker/
    notion/
      client.go
      mapper.go
      config.go
  jobqueue/
    sqlite/
      repository.go
      locker.go
      mapper.go
  toolprovider/
    platform/
      fs/
        read_file.go
        write_file.go
        list_dir.go
      git/
        status.go
        diff.go
        commit.go
      shell/
        exec.go
      provider.go
    mcpbeta/
      provider.go
      config.go
```

### Criterio de separación

- **Un adapter por implementación concreta**: `deepseek/`, `notion/`, `sqlite/`.
- **`platform/`**: tools nativas del agente (fs, git, shell), provistas directamente.
- **`mcpbeta/`**: tools externas conectadas vía MCP server config.

## Infrastructure

Código compartido que no implementa un puerto específico pero es usado por múltiples adapters. Estructura: **`infrastructure/{service}`** (ej. `sqlite`, `notion`). Un `go.mod` por servicio.

```
infrastructure/
  sqlite/
    go.mod
    db.go
    migrations.go
  notion/
    go.mod
    client.go
    auth.go
```

Se usa **solo si el código empieza a repetirse** entre adapters. No es obligatorio desde el inicio.

## Reglas de dependencia

```
domain  ←  ports  ←  usecases / services  ←  adapters
                                             ←  infrastructure
                                                    ←  presentation/
```

| Capa | Puede depender de |
|------|-------------------|
| `domain` | Nada |
| `ports` | `domain` |
| `usecases` | `domain`, `ports` |
| `services` | `domain`, `ports` |
| `workers` | `usecases`, `services` |
| `dto` | `domain` (tipos básicos) |
| `adapters` | `ports`, `domain`, `infrastructure` |
| `infrastructure` | Librerías externas, `domain` (tipos) |
| `presentation/` | Todo. Es la única capa que conoce todas las demás. |

**Regla fundamental**: el flujo de dependencia va siempre hacia adentro. Ningún paquete del core importa adapters ni infrastructure.

**Regla de configuración**: solo `presentation/` lee variables de entorno, archivos de config y flags. Toda otra capa recibe su configuración como valores concretos vía constructor.

## Regla para ubicar código

| Pregunta | Ubicación |
|----------|-----------|
| ¿Qué **es** un job / issue / resultado? | `domain` |
| ¿Qué **contrato** necesita el sistema hacia afuera? | `ports` |
| ¿Qué **acción** expone el sistema? | `usecases` |
| ¿**Cómo** corre el agente internamente? | `services` |
| ¿**Quién** consume trabajo de la cola? | `workers` |
| ¿Qué **forma** tiene la data entre capas? | `dto` |
| ¿**Cómo** se habla con DeepSeek / Notion / SQLite? | `adapters` |
| ¿**Quién** lee config, crea dependencias y arranca? | `presentation/` |

## Estrategia de go.mod

Un `go.work` en la raíz del proyecto como workspace de Go. Módulos separados por fronteras de responsabilidad:

```
go.work
src/
  core/go.mod                                    ← todo el core en un módulo
  adapters/
    llmclient/deepseek/go.mod                    ← uno por adapter (port/provider)
    issuetracker/notion/go.mod
    jobqueue/sqlite/go.mod
    toolprovider/platform/go.mod
    toolprovider/mcpbeta/go.mod
  infrastructure/
    sqlite/go.mod                                ← uno por servicio
    notion/go.mod
  presentation/
    worker/go.mod                                ← uno por entry point
```

**Criterio**: un módulo por frontera de responsabilidad, no por paquete. El core es un solo módulo porque sus paquetes internos (domain, ports, application) se importan entre sí libremente. Cada adapter es un módulo independiente porque tiene sus propias dependencias externas y no debería arrastrar las de otro adapter. La estructura **`adapters/{port}/{provider}`** y **`infrastructure/{service}`** refleja la organización por responsabilidad.

## Flujo principal

```
IssueTracker (Notion)
       │
       ▼
  sync_issues ──→ JobQueue (SQLite)
                       │
                       ▼
                issue_worker
                       │
                       ▼
              process_issue (use case)
                       │
                       ▼
              agent_runner (service)
               ┌──────┼──────┐
               ▼      ▼      ▼
          LLMClient  Tools  Workspace
         (DeepSeek) (fs,git) (worktree)
                       │
                       ▼
                 PR en GitHub
```
