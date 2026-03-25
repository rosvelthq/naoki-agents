# Backlog

Estado actual del proyecto y lo que viene después, organizado por prioridad.

---

## Lo que funciona hoy

La arquitectura central ya está armada de punta a punta. El modelo de dominio tiene las entidades principales (Issue, Job con máquina de estados, Agent, Tool, Phase, Checkpoint) y todas las interfaces de puertos están definidas: LLMClient, IssueTracker, JobQueue, WorkspaceManager, ToolProvider, ResolutionEngine, CommandRunner y Logger.

Los casos de uso principales ya existen: procesar un issue, sincronizar issues del tracker, reintentar un job y cancelarlo. Los dos workers también están listos: el IssueWorker saca jobs de la cola con concurrencia acotada y recuperación de panics, y el SyncWorker hace polling periódico al tracker.

Del lado de los adaptadores, tenemos DeepSeek como proveedor LLM (con soporte multi-modelo, tool calling y razonamiento), Notion como tracker, SQLite como cola de jobs, Git para worktrees, herramientas de plataforma (filesystem, git, shell), MCP en beta, y el motor Muttsu1 que orquesta el pipeline completo de 6 fases con bucles de agente, presupuesto de tokens y checkpoints para resumir ejecuciones.

La capa de presentación carga configuración desde YAML con overrides por variables de entorno, conecta todas las dependencias, maneja el ciclo de vida con shutdown graceful y loguea de forma estructurada.

---

## Lo que falta

### P0 — Lo imprescindible para las primeras ejecuciones reales

- [ ] **Test de integración end-to-end**: Necesitamos correr el pipeline completo contra un repo de prueba con un issue real (o mockeado) para validar que el camino feliz funciona de verdad.
- [ ] **Recuperación de errores en ProcessIssue**: Si el worktree se crea pero el pipeline se cae a mitad de camino, la lógica de limpieza existe pero los casos borde no están probados.
- [ ] **Resumir desde checkpoints**: El dominio soporta checkpoints, pero el worker todavía no intenta retomar un job fallido desde su último checkpoint.
- [ ] **Ruta hardcodeada en DeepSeek**: El tracing de debug escribe a una ruta absoluta (`/Users/me/src/naoki-dist/assets/logs/out.log`). Hay que moverlo a configuración o eliminarlo.
- [ ] **Escalación de tier de modelo**: Las configuraciones de fase definen tiers, pero no hay lógica para escalar (si SIMPLE falla, reintentar como STANDARD).

### P1 — Soporte multi-proyecto

Hoy Naoki asume que hay un solo proyecto (un repo, un tracker). Los drafts ya especifican cómo debería funcionar con varios proyectos:

- [ ] **Entidad Project**: Modelo de dominio para Project con nombre, lista de repositorios y lista de issue trackers.
- [ ] **Schema de base de datos**: Tablas de Projects, Repositories e Isstrackers (la especificación está en `docs/drafts/configuration/database.md`).
- [ ] **CLI y API REST**: Comandos como `naoki project create|list|get|delete` y subcomandos para repositorios e issue trackers (especificados en `docs/drafts/projects/`).
- [ ] **Routing de tickets**: Determinar a qué proyecto y repo pertenece un issue según su fuente en el tracker.
- [ ] **Worktrees por proyecto**: Que el workspace manager sepa en qué repositorio crear cada worktree.

### P1 — Más proveedores LLM

- [ ] **Adaptador de Anthropic (Claude)**: Misma interfaz de puerto, diferente API.
- [ ] **Adaptador de OpenAI**: Misma interfaz de puerto, diferente API.
- [ ] **Normalización entre proveedores**: Asegurar que todos los adaptadores manejen errores, tool calls y conteo de tokens de forma consistente.

### P1 — Más issue trackers

- [ ] **Adaptador de Linear**: Ya hay un stub en `docs/drafts/adapters/issue-trackers/linear.md`, pero está casi todo por hacer.
- [ ] **Gaps del adaptador de Notion**: Falta detección de cambios, diff a nivel de campo y migrar de API key a OAuth2.

### P2 — Inteligencia en el pipeline

- [ ] **Detección de estancamiento**: Identificar cuando el agente está dando vueltas en círculo (mismo error repetido), oscilando (arregla A y rompe B, arregla B y rompe A), sin progreso (hace cambios pero los mismos tests siguen fallando) o con rendimientos decrecientes.
- [ ] **Estrategias de recuperación**: Simplificar el enfoque, probar un approach alternativo, buscar la causa raíz, reducir alcance, o escalar a un humano.
- [ ] **Puntuación de confianza**: Que la fase de ingestion produzca un score de 0 a 100 que determine si se procede, se hacen preguntas de clarificación, o se salta el issue.
- [ ] **Loop de clarificación**: Para issues con confianza media (50-79), publicar preguntas específicas en el tracker y esperar respuesta antes de continuar.
- [ ] **Escalación dinámica de modelo**: Subir automáticamente el tier del modelo cuando una fase falla con el tier actual.

### P2 — Loop de code review

- [ ] **Auto-review después de implementar**: Correr un ciclo evolutivo donde se identifican problemas, se corrigen y se vuelve a revisar, hasta un máximo de 3 ciclos.
- [ ] **Detección de convergencia**: Si los mismos problemas aparecen ciclo tras ciclo, parar y escalar en vez de seguir iterando.
- [ ] **Categorías de review**: Lógica, patrones, seguridad, rendimiento. Priorizar las correcciones por severidad.

### P2 — Estrategia de testing

- [ ] **Pirámide invertida de tests**: Priorizar tests E2E sobre unitarios durante la implementación.
- [ ] **Fase de verificación con tests reales**: Ejecutar tests, validar cobertura y diagnosticar fallos con ciclos de reintento.
- [ ] **Estancamiento en tests**: Detectar cuando los arreglos de tests no están avanzando (máximo 5 ciclos de fix).

### P3 — Observabilidad y eventos

- [ ] **Event store**: Logging basado en SQLite con tablas para ejecuciones, eventos, ciclos de fix, ciclos de review y uso de modelos.
- [ ] **Consultas de métricas**: CLI para ver resúmenes, incidentes de estancamiento, análisis de fallos y estadísticas de uso de modelos.
- [ ] **Resumir desde eventos**: Usar el historial de eventos para retomar pipelines desde cualquier fase.

### P3 — Notificaciones e integraciones

- [ ] **Notificaciones por Slack**: Avisos en momentos clave del pipeline (iniciado, PR creado, fallo, issue devuelto).
- [ ] **Auto-merge de PRs**: Sistema de puntuación basado en confianza para decidir si hacer merge automático.
- [ ] **Pipeline de revisión de PRs**: No solo crear PRs, sino también revisar PRs externos.

### P3 — Scheduling y automatización

- [ ] **Scheduler externo**: Runner periódico (launchd o cron) para polling de tickets y revisión de PRs.
- [ ] **Email a ticket**: Ingerir correos y crear issues en el tracker automáticamente.
- [ ] **Resumen de salud**: Informe periódico del estado del sistema, throughput y tasas de estancamiento.

### P3 — Ejecución paralela

- [ ] **Paralelismo entre proyectos**: Correr tickets de distintos proyectos al mismo tiempo (máximo N concurrentes).
- [ ] **Paralelismo dentro de un ticket**: Los pasos de implementación pueden tener un grafo de dependencias, y los pasos independientes se ejecutan en paralelo.
- [ ] **Secuenciación dentro del mismo proyecto**: Asegurar que los tickets del mismo repo se ejecuten uno a la vez para evitar conflictos en git.

---

## Estado de los documentos de diseño

| Documento | Estado |
|----------|--------|
| Vista general de arquitectura | Completo |
| Fases del pipeline | Completo |
| Resolución de modelos | Completo |
| Agent runner | Completo |
| Puerto: LLM Client | Completo |
| Puerto: Job Queue | Completo |
| Puerto: Workspace Manager | Completo |
| Puerto: Issue Tracker | Completo (readiness, devolución, detección de cambios) |
| Adaptador: Notion | Stub (mapeo de campos y detección de cambios pendientes) |
| Adaptador: Linear | Stub |
| Adaptador: DeepSeek | Sin documentar |
| Configuración: Base de datos | Completo |
| Configuración: Worker | Completo |
| Gestión de proyectos (CLI/REST) | Completo (9 comandos especificados) |
