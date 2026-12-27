# La historia de Naoki

El desarrollo fue de febrero a octubre de 2026. Los últimos 2 cambios en diciembre completaron los 465 commits de la reconstrucción, agrupados en 75 capítulos. Otros 4 prepararon el archivo público.

## Sobre este historial

Reconstruimos este historial a partir del repositorio privado original.

- Por lo general, agrupamos cada pull request de desarrollo en un commit y conservamos su número original.
- Algunos cambios llegaron por otras ramas antes de que se registrara su pull request. Por eso las fechas pueden diferir. Conservamos el día y fijamos la hora al mediodía UTC.
- En cada pull request recreado puedes consultar la fecha original.
- Omitimos Terraform, los workflows y los documentos internos. Por eso algunos commits no muestran cambios.

## Decisiones

Cada una dice qué problema había, qué se decidió, qué se descartó y qué pasó después.

- [Un solo loop en vez de fases fijas](decisions/01-one-agent-loop.es.md), marzo a mayo de 2026
- [Cada máquina prepara su propio disco](decisions/02-guest-owned-disks.es.md), octubre de 2026
- [De capas a servicios](decisions/03-from-layers-to-services.es.md), septiembre y octubre de 2026

## 1. Codara: el origen

Un agente de programación en la terminal, hecho como prueba de concepto: un loop, unas herramientas y varios proveedores de modelos. De aquí viene la separación entre puertos y adaptadores.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 1.1 | [El loop mínimo: modelo, tools y shell](https://github.com/rosvelthq/naoki-agents/commits/60b20162ffab) | 2026-02-27 a 2026-02-28 | 6 |
| 1.2 | [Puertos y adapters; Claude Code como director](https://github.com/rosvelthq/naoki-agents/compare/60b20162ffab...956e5eca26e8) | 2026-02-28 a 2026-03-01 | 5 |
| 1.3 | [Un agente que entiende git y el proyecto](https://github.com/rosvelthq/naoki-agents/compare/956e5eca26e8...99e59245fe69) | 2026-03-01 | 3 |
| 1.4 | [Loop endurecido y tools de seguridad](https://github.com/rosvelthq/naoki-agents/compare/99e59245fe69...474f9c0194fa) | 2026-03-03 | 3 |
| 1.5 | [Modelos locales con Ollama](https://github.com/rosvelthq/naoki-agents/compare/474f9c0194fa...fd2a0c423a95) | 2026-03-04 | 2 |
| 1.6 | [Herramientas web y navegación por el código con LSP](https://github.com/rosvelthq/naoki-agents/compare/fd2a0c423a95...7b74dfc67f7c) | 2026-03-04 | 2 |
| 1.7 | [MCP, plugins y transporte HTTP](https://github.com/rosvelthq/naoki-agents/compare/7b74dfc67f7c...590825e80004) | 2026-03-04 a 2026-03-05 | 5 |

## 2. Naoki 1: el worker

Naoki pasó a ser un worker que tomaba tareas de un tablero externo y abría pull requests. Añadimos dos alternativas al proceso de seis fases. Ambas usaban [un solo loop de agente](decisions/01-one-agent-loop.es.md).

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 2.1 | [Dominio, puertos y pipeline](https://github.com/rosvelthq/naoki-agents/compare/590825e80004...39f4af54b614) | 2026-03-07 a 2026-03-09 | 5 |
| 2.2 | [Cola SQLite, tools, Notion y PRs](https://github.com/rosvelthq/naoki-agents/compare/39f4af54b614...88d31e0bf288) | 2026-03-09 a 2026-03-11 | 6 |
| 2.3 | [Quitar complejidad accidental y recuperar worktrees](https://github.com/rosvelthq/naoki-agents/compare/88d31e0bf288...03a5432af2a3) | 2026-03-13 a 2026-03-18 | 5 |
| 2.4 | [El motor muttsu1 y el primer loop de hatsu1](https://github.com/rosvelthq/naoki-agents/compare/03a5432af2a3...0670acb7ac8c) | 2026-03-18 a 2026-03-25 | 3 |
| 2.5 | [Proyectos, multi-repo y CLI](https://github.com/rosvelthq/naoki-agents/compare/0670acb7ac8c...3dd8a1aab3a7) | 2026-03-29 | 1 |
| 2.6 | [API REST de proyectos](https://github.com/rosvelthq/naoki-agents/compare/3dd8a1aab3a7...251123911cbe) | 2026-03-30 a 2026-03-31 | 2 |
| 2.7 | [Tools web y el motor hatsu2](https://github.com/rosvelthq/naoki-agents/compare/251123911cbe...54c0d4078082) | 2026-03-31 a 2026-04-02 | 3 |

## 3. Naoki 2: empezar de nuevo

Empezamos el nuevo servicio y archivamos el worker. Naoki gestionaba sus propios tickets en un servidor. El archivo NAOKIFILE indicaba cómo compilar y ejecutar cada proyecto.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 3.1 | [Inicio del servicio y archivo del worker](https://github.com/rosvelthq/naoki-agents/compare/54c0d4078082...a11515d604d4) | 2026-04-10 | 3 |
| 3.2 | [Tickets propios y GitHub App](https://github.com/rosvelthq/naoki-agents/compare/a11515d604d4...95a426cbc0d9) | 2026-04-12 a 2026-04-17 | 2 |
| 3.3 | [Aislamiento con Kata y cambios del Workbench](https://github.com/rosvelthq/naoki-agents/compare/95a426cbc0d9...fd0a6f488724) | 2026-04-24 a 2026-04-26 | 2 |
| 3.4 | [Formato propio de entorno; de Kata a Docker](https://github.com/rosvelthq/naoki-agents/compare/fd0a6f488724...c59cfb467d07) | 2026-05-03 | 1 |
| 3.5 | [Tickets de code review](https://github.com/rosvelthq/naoki-agents/compare/c59cfb467d07...9e03efdab704) | 2026-05-03 a 2026-05-11 | 4 |
| 3.6 | [Organizaciones, permisos y plantillas](https://github.com/rosvelthq/naoki-agents/compare/9e03efdab704...f7fd0e7366ec) | 2026-05-14 a 2026-05-17 | 2 |

## 4. Actualizaciones en tiempo real y gestión común de trabajos

La interfaz empezó a recibir cambios en tiempo real. Unificamos los loops del agente y dimos una estructura común a los trabajos en segundo plano.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 4.1 | [RLS, loop unificado y puerto Environments](https://github.com/rosvelthq/naoki-agents/compare/f7fd0e7366ec...3d7b8e4fc6de) | 2026-05-18 a 2026-05-23 | 6 |
| 4.2 | [Eventos en tiempo real](https://github.com/rosvelthq/naoki-agents/compare/3d7b8e4fc6de...009144d644e2) | 2026-05-24 a 2026-05-27 | 4 |
| 4.3 | [Despacho de jobs](https://github.com/rosvelthq/naoki-agents/compare/009144d644e2...dd62ec6f4b6d) | 2026-05-28 a 2026-05-31 | 15 |
| 4.4 | [Ejecución más delgada y modelo por job](https://github.com/rosvelthq/naoki-agents/compare/dd62ec6f4b6d...9a58903cbe94) | 2026-06-01 a 2026-06-02 | 3 |
| 4.5 | [Workbench y layout por caso de uso](https://github.com/rosvelthq/naoki-agents/compare/9a58903cbe94...913518dcdb19) | 2026-06-04 a 2026-06-07 | 9 |

## 5. Trabajo en paralelo

Los workers podían ejecutar tickets independientes en paralelo y esperar a que terminaran los que necesitaban. También aislamos los datos de cada organización.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 5.1 | [Backlogs, eventos de tickets y análisis de dependencias](https://github.com/rosvelthq/naoki-agents/compare/913518dcdb19...659a4adabed9) | 2026-06-11 | 5 |
| 5.2 | [Subdivisión de tickets y workers paralelos](https://github.com/rosvelthq/naoki-agents/compare/659a4adabed9...b4e40c426718) | 2026-06-13 a 2026-06-18 | 3 |
| 5.3 | [Dependencias y entrega continua](https://github.com/rosvelthq/naoki-agents/compare/b4e40c426718...0e860f10e74b) | 2026-06-20 a 2026-06-22 | 6 |
| 5.4 | [El asistente y sus tools](https://github.com/rosvelthq/naoki-agents/compare/0e860f10e74b...57b13e597341) | 2026-06-26 a 2026-06-28 | 4 |
| 5.5 | [Aislamiento de los datos de cada organización](https://github.com/rosvelthq/naoki-agents/compare/57b13e597341...88424a0bc50d) | 2026-06-30 | 1 |

## 6. NAOKIFILE, previews y sesiones

En una sesión interactiva podías trabajar con un agente mientras veías la aplicación en marcha. Los chats, los comentarios y las sesiones acabaron compartiendo el mismo modelo de hilos.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 6.1 | [NAOKIFILE v2, tablero y asignación de tickets](https://github.com/rosvelthq/naoki-agents/compare/88424a0bc50d...4462741d5981) | 2026-07-01 a 2026-07-02 | 2 |
| 6.2 | [Vistas previas en Docker y cambios del tablero](https://github.com/rosvelthq/naoki-agents/compare/4462741d5981...c2e9e5dd12bb) | 2026-07-05 | 3 |
| 6.3 | [Piloto de servicios](https://github.com/rosvelthq/naoki-agents/compare/c2e9e5dd12bb...e58a558726a8) | 2026-07-06 | 3 |
| 6.4 | [Imágenes y configuración](https://github.com/rosvelthq/naoki-agents/compare/e58a558726a8...771fb37471e4) | 2026-07-06 | 4 |
| 6.5 | [Opciones de diseño e integración manual de pull requests](https://github.com/rosvelthq/naoki-agents/compare/771fb37471e4...e0bc5dc0623d) | 2026-07-06 | 2 |
| 6.6 | [Servidores MCP de la organización y ramas de repositorios](https://github.com/rosvelthq/naoki-agents/compare/e0bc5dc0623d...56b2cfea421a) | 2026-07-08 a 2026-07-09 | 2 |
| 6.7 | [Autenticación, habilidades del asistente y sesiones interactivas](https://github.com/rosvelthq/naoki-agents/compare/56b2cfea421a...1807d79373fb) | 2026-07-09 a 2026-07-11 | 5 |
| 6.8 | [Variables, goxdi y chat agéntico](https://github.com/rosvelthq/naoki-agents/compare/1807d79373fb...b6c5c9ff7068) | 2026-07-15 a 2026-07-16 | 8 |
| 6.9 | [El hilo como fuente de verdad](https://github.com/rosvelthq/naoki-agents/compare/b6c5c9ff7068...5e69a4fcb45c) | 2026-07-18 a 2026-07-20 | 2 |

## 7. A la nube

Desplegamos Naoki en AWS. El arranque de los contenedores en Fargate tardaba demasiado para las sesiones interactivas.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 7.1 | [Integración de pull requests desde una sesión](https://github.com/rosvelthq/naoki-agents/compare/5e69a4fcb45c...e7c68b8f09b6) | 2026-07-20 | 4 |
| 7.2 | [Pins en previews, hilos y Slack](https://github.com/rosvelthq/naoki-agents/compare/e7c68b8f09b6...639f6c41b3c9) | 2026-07-26 | 3 |
| 7.3 | [Dockerización de la API](https://github.com/rosvelthq/naoki-agents/compare/639f6c41b3c9...f9499a5d7b08) | 2026-07-27 | 1 |
| 7.4 | [Pipelines y CI rehechos](https://github.com/rosvelthq/naoki-agents/compare/f9499a5d7b08...03258f8056f8) | 2026-07-27 a 2026-08-02 | 19 |
| 7.5 | [Entornos en ECS Fargate](https://github.com/rosvelthq/naoki-agents/compare/03258f8056f8...8091e1c6ad23) | 2026-08-02 a 2026-08-03 | 9 |
| 7.6 | [Persistencia de sesiones, ramas de Supabase y facturación](https://github.com/rosvelthq/naoki-agents/compare/8091e1c6ad23...8ab087e59fee) | 2026-08-10 a 2026-08-16 | 7 |
| 7.7 | [Interrupciones, consumo e imágenes en chat](https://github.com/rosvelthq/naoki-agents/compare/8ab087e59fee...345d4dc90079) | 2026-08-19 a 2026-08-26 | 17 |

## 8. MicroVMs propias

Los entornos pasaron a microVMs de Firecracker en un nodo propio. A mediados de septiembre, Naoki estaba en producción.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 8.1 | [Firecracker en un nodo dedicado](https://github.com/rosvelthq/naoki-agents/compare/345d4dc90079...0165590cd434) | 2026-08-29 a 2026-09-03 | 22 |
| 8.2 | [Herramientas y trabajos dentro de los pods](https://github.com/rosvelthq/naoki-agents/compare/0165590cd434...42aa860e508c) | 2026-09-03 a 2026-09-06 | 9 |
| 8.3 | [Ecosystem, Pod y Driver](https://github.com/rosvelthq/naoki-agents/compare/42aa860e508c...74b2009600bc) | 2026-09-06 a 2026-09-07 | 3 |
| 8.4 | [Metadatos de compilación y automatización del despliegue](https://github.com/rosvelthq/naoki-agents/compare/74b2009600bc...2d67a57ab372) | 2026-09-07 | 9 |
| 8.5 | [Recuperación del nodo y evaluación de tickets](https://github.com/rosvelthq/naoki-agents/compare/2d67a57ab372...3f57b4352a94) | 2026-09-07 a 2026-09-09 | 6 |
| 8.6 | [Producción](https://github.com/rosvelthq/naoki-agents/compare/3f57b4352a94...316ff7c1fa99) | 2026-09-09 a 2026-09-13 | 9 |

## 9. Contratos que se pueden probar

Definimos un contrato común y pruebas de conformidad para los drivers de entornos. Ecosystem fue el primer servicio extraído a `source/services`, después del piloto de julio dentro de la aplicación por capas. Sustituimos el antiguo driver de Metal y conservamos el puerto interno.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 9.1 | [Perfiles de modelos, cola de trabajos y sincronización de ramas](https://github.com/rosvelthq/naoki-agents/compare/316ff7c1fa99...a52bdc994863) | 2026-09-14 a 2026-09-15 | 4 |
| 9.2 | [Conflictos resueltos por el agente y migraciones tras el merge](https://github.com/rosvelthq/naoki-agents/compare/a52bdc994863...04b32c46af27) | 2026-09-15 a 2026-09-23 | 10 |
| 9.3 | [El contrato de Ecosystem y su suite de conformidad](https://github.com/rosvelthq/naoki-agents/compare/04b32c46af27...e2b40a4a3f43) | 2026-09-23 | 6 |
| 9.4 | [Adaptadores de ejecución y autenticación MCP](https://github.com/rosvelthq/naoki-agents/compare/e2b40a4a3f43...1c94e2244197) | 2026-09-23 a 2026-09-29 | 5 |

## 10. Historial de conversaciones

Cambiamos la forma de guardar las conversaciones. Las sesiones interactivas pasaron a ser la forma principal de trabajar. Desactivamos los flujos autónomos y añadimos memoria al agente.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 10.1 | [Cargar los mensajes más recientes](https://github.com/rosvelthq/naoki-agents/compare/1c94e2244197...cbc90035cc44) | 2026-10-03 | 1 |
| 10.2 | [Historial plano y estado derivado de la conversación](https://github.com/rosvelthq/naoki-agents/compare/cbc90035cc44...5fd0b1d2b62f) | 2026-10-04 | 2 |
| 10.3 | [Reversión y recuperación del servicio de conversaciones](https://github.com/rosvelthq/naoki-agents/compare/5fd0b1d2b62f...4f0ca050e348) | 2026-10-04 a 2026-10-05 | 10 |
| 10.4 | [Reservas de trabajos y paso a las sesiones interactivas](https://github.com/rosvelthq/naoki-agents/compare/4f0ca050e348...2002aca38420) | 2026-10-05 a 2026-10-06 | 4 |
| 10.5 | [Comprobación de que las vistas previas responden y primeras herramientas de memoria](https://github.com/rosvelthq/naoki-agents/compare/2002aca38420...a2a20916cea1) | 2026-10-06 a 2026-10-07 | 7 |
| 10.6 | [Memoria del agente y retroceso en las sesiones](https://github.com/rosvelthq/naoki-agents/compare/a2a20916cea1...0c765e10ceec) | 2026-10-07 | 15 |

## 11. Un producto usable

Podías comentar en la vista previa, crear una sesión a partir de otra y usar tus propias claves de modelos. Cada organización podía fijar límites de uso.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 11.1 | [Comentarios en las vistas previas](https://github.com/rosvelthq/naoki-agents/compare/0c765e10ceec...1fdccde1cdbe) | 2026-10-07 a 2026-10-08 | 3 |
| 11.2 | [Plantillas y PRs confiables](https://github.com/rosvelthq/naoki-agents/compare/1fdccde1cdbe...0a4a8bd42227) | 2026-10-08 a 2026-10-09 | 12 |
| 11.3 | [Tokens de GitHub y claves de datos por organización](https://github.com/rosvelthq/naoki-agents/compare/0a4a8bd42227...19257863a493) | 2026-10-11 | 5 |
| 11.4 | [BYOK, catálogo y límites](https://github.com/rosvelthq/naoki-agents/compare/19257863a493...8461f9674969) | 2026-10-11 a 2026-10-13 | 26 |
| 11.5 | [Forks de sesión](https://github.com/rosvelthq/naoki-agents/compare/8461f9674969...190624514fe8) | 2026-10-14 | 9 |
| 11.6 | [Vistas previas que sobreviven a los fallos de la aplicación, y herramientas nativas de archivos](https://github.com/rosvelthq/naoki-agents/compare/190624514fe8...8d4e0f210517) | 2026-10-14 a 2026-10-16 | 16 |

## 12. Seguridad y rendimiento del nodo

Aislamos el tráfico de las máquinas invitadas y añadimos la opción de que [cada una preparara su propio disco](decisions/02-guest-owned-disks.es.md). Con las imágenes en caché, el arranque en el nodo bajó de 28 a 0,5 segundos. Dos arranques completos a través de la API tardaron 42 y 47 segundos.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 12.1 | [Imágenes sin Docker](https://github.com/rosvelthq/naoki-agents/compare/8d4e0f210517...7153c39063c7) | 2026-10-16 a 2026-10-18 | 8 |
| 12.2 | [Seguridad del nodo: jailer, vsock y aislamiento de red](https://github.com/rosvelthq/naoki-agents/compare/7153c39063c7...c362c81372d8) | 2026-10-21 a 2026-10-23 | 11 |
| 12.3 | [Fiabilidad de los modelos, facturación y contexto de las sesiones](https://github.com/rosvelthq/naoki-agents/compare/c362c81372d8...7489681baf1b) | 2026-10-23 | 7 |
| 12.4 | [Discos gestionados por el invitado y compilaciones más rápidas](https://github.com/rosvelthq/naoki-agents/compare/7489681baf1b...1e5430ef8fc7) | 2026-10-24 | 8 |
| 12.5 | [Responsabilidad sobre los recursos compartidos del nodo](https://github.com/rosvelthq/naoki-agents/compare/1e5430ef8fc7...946089a87150) | 2026-10-24 | 5 |
| 12.6 | [Cambios de modelos y últimos refactors](https://github.com/rosvelthq/naoki-agents/compare/946089a87150...3379cb9a3319) | 2026-10-26 a 2026-10-29 | 19 |

## 13. El cierre

Ajustamos la configuración predeterminada, corregimos varios fallos y preparamos el archivo.

| | Capítulo | Días | Commits |
|---|---|---|---:|
| 13.1 | [Últimas medidas de protección y el nombre del asistente](https://github.com/rosvelthq/naoki-agents/compare/3379cb9a3319...eaa5231c203c) | 2026-12-23 a 2026-12-26 | 2 |
