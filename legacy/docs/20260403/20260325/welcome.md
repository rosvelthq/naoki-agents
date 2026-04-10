# Bienvenido a Naoki

Naoki (ナオキ) es un agente autónomo de desarrollo de software escrito en Go. Su trabajo es sencillo de explicar: toma issues de un tracker externo, los analiza a fondo a través de un pipeline de varias fases, escribe código y entrega pull requests, todo sin intervención humana.

## Cómo funciona

El flujo general es así:

```
Issue Tracker ──► Cola de trabajos ──► Pipeline de 6 fases ──► Pull Request
   (Notion)          (SQLite)           (motor Muttsu1)          (GitHub)
```

Un worker llamado **SyncWorker** revisa el issue tracker cada 5 minutos buscando issues asignados. Cada issue que encuentra se convierte en un **Job** dentro de una cola con prioridad, donde la urgencia y la proximidad de la fecha límite determinan el orden.

Otro worker, el **IssueWorker**, va sacando jobs de esa cola y los pasa al motor de resolución. Este motor crea un **git worktree** aislado, ejecuta todo el pipeline, hace commit del resultado y abre un PR en GitHub. Al final, actualiza el estado del issue en el tracker con el resultado.

## El pipeline

Cada issue pasa por seis fases secuenciales:

| # | Fase | Tipo | Qué hace |
|---|------|------|----------|
| 1 | **Ingestion** | Llamada directa al LLM | Lee el issue y lo convierte en contexto estructurado, evaluando confianza y complejidad |
| 2 | **Exploration** | Bucle de agente | Navega el repositorio, lee archivos y construye un entendimiento del código |
| 3 | **Synthesis** | Llamada directa al LLM | Genera un análisis técnico: qué hay que cambiar, dónde y qué riesgos existen |
| 4 | **Planning** | Llamada directa al LLM | Produce un plan de implementación paso a paso |
| 5 | **Implementation** | Bucle de agente | Ejecuta el plan: escribe código usando herramientas de filesystem, git y shell |
| 6 | **Verification** | Bucle de agente | Valida la implementación; si falla, reintenta desde la fase de planning |

Las fases usan dos tipos de ejecución:
- **Llamada directa al LLM**: un solo request y una sola respuesta. Así funcionan ingestion, synthesis y planning.
- **Bucle de agente (ReAct)**: un ciclo iterativo donde el agente llama herramientas, observa resultados y decide qué hacer después, con presupuesto de tokens y límite de iteraciones. Así funcionan exploration, implementation y verification.

## Arquitectura

Naoki sigue una **arquitectura hexagonal** (puertos y adaptadores):

```
┌─────────────────────────────────────────────┐
│                   Core                       │
│  domain/      Entidades y reglas de negocio  │
│  ports/       Interfaces (lo que la app necesita) │
│  application/ Casos de uso y workers         │
└──────────────────┬──────────────────────────┘
                   │ implementa
┌──────────────────▼──────────────────────────┐
│               Adaptadores                    │
│  llmclient/deepseek   Proveedor LLM         │
│  issuetracker/notion  Fuente de issues       │
│  jobqueue/sqlite      Persistencia           │
│  workspace/git        Gestión de worktrees   │
│  toolprovider/        Herramientas (plataforma + MCP) │
│  resolutionengine/    Orquestador del pipeline │
└──────────────────┬──────────────────────────┘
                   │ conecta
┌──────────────────▼──────────────────────────┐
│             Presentación                     │
│  worker/   Config, inyección de deps, ciclo de vida │
└─────────────────────────────────────────────┘
```

La idea central es que cada dependencia externa vive detrás de una interfaz (puerto). Los adaptadores son intercambiables sin tocar la lógica de negocio. Si mañana queremos cambiar DeepSeek por Claude o Notion por Linear, solo hay que escribir un nuevo adaptador.

## Layout de módulos Go

El proyecto usa un workspace multi-módulo. Cada adaptador tiene su propio `go.mod` con una directiva `replace` que apunta al módulo core:

```
src/
├── core/go.mod                    # Sin dependencias externas
├── adapters/llmclient/deepseek/go.mod
├── adapters/issuetracker/notion/go.mod
├── adapters/jobqueue/sqlite/go.mod
├── adapters/workspace/git/go.mod
├── adapters/toolprovider/*/go.mod
├── adapters/resolutionengine/muttsu1/go.mod
├── infrastructure/sqlite/go.mod
├── infrastructure/notion/go.mod
└── presentation/worker/go.mod     # Importa todo, conecta las piezas
```

## Herramientas del agente

Durante las fases de bucle de agente, Naoki tiene acceso a estas herramientas:

- **Filesystem** (6): leer, escribir, editar archivos, listar directorios, buscar contenido y encontrar archivos
- **Git** (6): status, diff, commit, log, checkout, branch
- **Shell** (1): ejecutar comandos arbitrarios
- **MCP** (opcional): servidores de herramientas externos vía Model Context Protocol

Todas las operaciones de archivos están confinadas a la raíz del worktree mediante `tool.ValidatePath`, lo que impide que el agente toque archivos fuera de su espacio de trabajo.

## Cómo ejecutar

La forma más directa de correr Naoki es con `go run` desde el directorio del worker, cargando las variables de entorno y apuntando al archivo de configuración:

```bash
cd src/presentation/worker
source /ruta/a/tu/.env
go run . -config /ruta/a/tu/naoki.yaml
```

El `.env` debe tener los secretos que la configuración referencia (como `DEEPSEEK_API_KEY` y `NOTION_TOKEN`). El archivo de configuración sigue el esquema de `naoki.example.yaml`.

También hay un Makefile con targets de conveniencia, aunque no manejan la configuración ni las variables de entorno:

```bash
make build    # compila el binario ./naoki-worker
make test     # corre tests de todos los módulos
make lint     # go vet en todos los módulos
make clean    # elimina el binario
```

## Documentación

- **[Reglas de contribución](./contributing/)** — cómo nombrar ramas, escribir commits y abrir PRs
- **[Documentación técnica](./drafts/)** — arquitectura, puertos, adaptadores, configuración, gestión de proyectos
