# 03. De capas a servicios

- **Estado:** adoptada en parte. De nueve piezas previstas, salieron tres.
- **Período:** septiembre–octubre de 2026

## Contexto

Naoki empezó con una arquitectura hexagonal: dominio, puertos, casos de uso y adaptadores, cada uno en su capa. Varias de sus reglas existían solo en documentos, y el código las incumplía.

También hacía falta desacoplar. Naoki cambiaba de dirección seguido, y la idea era poder mover una pieza sin arrastrar el resto. Si más adelante convenía, esa pieza podría correr como un servicio aparte. No se buscaban microservicios.

Antes de mover nada se hizo una prueba: dos agentes de programación recibieron la misma tarea sobre un ejemplo. Los dos cumplieron todas las reglas que verificaba el build. Las que solo estaban escritas las incumplieron, al menos en parte.

## Decisión

Agrupar el código por servicio. Cada uno es dueño de sus datos y expone un contrato pequeño; el resto queda en `internal/`, donde Go no deja entrar a los demás. Todo sigue corriendo en el mismo programa.

La migración va de a un servicio por vez, y cada paso agrega primero la regla que lo protege.

| Pieza | De qué se encarga | Resultado |
|---|---|---|
| Ecosystems | Máquinas, contenedores y su ciclo de vida | Salió: [`ecosystem`](../../source/services/ecosystem/) |
| Jobs | Cola, reservas y reintentos | Salió: [`jobmachine`](../../source/services/jobmachine/) |
| Conversations | Hilos y mensajes | Salió: [`conversations`](../../source/services/conversations/) |
| Agent Runtime | Loop, herramientas y límites | Hubo una primera versión (#350), cerrada sin integrarse. El runtime siguió en `source/service` |
| Actions | Pasos automáticos, como aplicar migraciones al hacer merge | No se empezó |
| Work | Proyectos, tickets y ejecución | No se empezó |
| Environments | La vista previa como parte del producto | No se empezó |
| Usage | Consumo y cuotas | No se empezó |
| Access | Identidad, organizaciones y permisos | No se empezó |

## Por qué esas tres

- **Ecosystems fue primero** porque su contrato ya existía a medias y tenía cuatro implementaciones sin una prueba común.
- **Jobs** contaba los trabajos activos cruzando tablas de tickets y proyectos. Ahora cada trabajo guarda las claves que necesita, y la cola no sabe qué es un ticket.
- **Conversations** salió junto con el rediseño del historial. Había que reescribir esa parte de todos modos, así que se escribió directamente en el lugar nuevo.

## Alternativas descartadas

- **Que un servicio lea las tablas de otro.** Es lo que había atado la cola a los tickets.
- **Migrar todo de una vez.** El número de servicios quedó abierto a propósito, para decidirlo al llegar a cada uno.

## Consecuencias

- Conviven las dos formas: la anterior en `source/service` y la nueva en `source/services`.
- El verificador de arquitectura rechaza las importaciones desde `source/service` en los paquetes de la estructura nueva. También rechaza cualquier infracción añadida a la lista existente.
- [`previewagent`](../../source/services/previewagent/) no estaba en el plan: nació después, ya con la forma nueva.
- La migración se detuvo en octubre, cuando la prioridad pasó a ser el producto.
