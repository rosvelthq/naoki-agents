Naoki es una plataforma de agentes de programación. Le pides un cambio y un agente trabaja en tu repositorio de GitHub, en su propio entorno y con una vista previa al lado. El resultado sale como pull request.

Aquí está el backend, hecho en Go. Empezó resolviendo tickets por su cuenta y terminó en sesiones, donde una persona y el agente trabajan juntos. Funciona de punta a punta y estuvo en producción.

Ya no se desarrolla. Lo publicamos en carne viva: con lo que salió bien, lo que quedó a medias y lo que hoy haríamos distinto.

El repositorio tiene unas 340.000 líneas de Go en 129 módulos. Más de un tercio de esas líneas está en archivos de pruebas.

- [La historia, por capítulos](history/README.es.md)
- [Las decisiones](history/README.es.md#decisiones)
- [Cómo correrlo](docs/running.es.md)

## Lo mejor que tiene

- **Los nodos.** [`nknode`](source/metalnode/) crea las máquinas virtuales y [`nkpod`](source/naokipod/) trabaja dentro de cada una. Cuando cada máquina pasó a [preparar su propio disco](source/metalnode/guest_disks.go), la parte del nodo en un arranque, con todo ya descargado, bajó de 28 segundos a 0,5. A través de la API, dos arranques completos tardaron 42 y 47 segundos.
- **Las vistas previas.** El [proxy](source/service/adapters/httpapi/platform/handlers/environments/proxy_upstream.go) es transparente: la aplicación cree que corre en `localhost` y casi nunca hay que tocar su configuración. Cada framework tiene sus mañas, y por aquí pasaron Next, Nuxt, Express, Django, Laravel, Spring Boot y .NET, entre otros. El propio agente escribe el archivo que los levanta, con [recetas internas para los casos comunes](source/service/core/application/library/memory/knowledge/platform/) para no repetir errores comunes.
- **No solo páginas web.** Una [aplicación de escritorio](source/service/core/application/library/memory/knowledge/platform/desktop-gui-novnc.md) también se ve y se maneja desde el navegador, y llegó a correr un escritorio completo. Cada servicio trae su [terminal](source/naokipod/pty.go), sin configurar nada.
- **Señalar en la página.** Se elige un elemento de la vista previa y [se comenta ahí mismo](source/services/previewagent/). El agente recibe [pistas de dónde está en el código](source/service/core/application/library/referencehints/resolve.go). La interfaz de desarrollo que viene aquí no lo trae activado.
- **El loop del agente.** [Uno solo](source/service/core/application/services/agentloop/engines/hatsu/loop.go) para el chat, las sesiones y los tickets. En una sesión se puede interrumpir, y también escribirle mientras trabaja.
- **Los jobs.** Cada worker toma un trabajo con una [reserva propia](source/services/jobmachine/). Si se queda colgado y el trabajo pasa a otro, el primero ya no puede cerrarlo.

Varias ideas vienen de afuera: frameworks empresariales, otros agentes de programación y plataformas en la nube.

## Por dónde entrar

| Si quieres saber | Empieza aquí |
|---|---|
| Cómo se ejecuta un ticket y se publica su resultado | [Worker de ejecución](source/service/adapters/workers/execution/handler.go) |
| Cómo se evita que dos workers tomen el mismo trabajo | [Reserva de trabajos](source/services/jobmachine/postgres/claim.go) |
| Qué pasa si una máquina arranca pero la respuesta se pierde | [Contrato del runtime](source/services/ecosystem/ecosystem.go) |
| Cómo se detecta al arrancar un error de cableado | [Comprobación de arranque](source/service/presentation/service/internal/bootstrap/composition/smoke.go) |
| Cómo se comprueba que una cuenta pertenece a la organización | [Middleware de organización](source/service/adapters/httpapi/platform/internal/middleware/organization.go) |
| Cómo las reglas de arquitectura se volvieron un programa | [Verificador de reglas](scripts/service/rulecheck/main.go) |

## En carne viva

- Conviven dos arquitecturas: hexagonal en [`source/service`](source/service/) y slices en [`source/services`](source/services/). El cambio de una a otra quedó abierto. [El plan](history/decisions/03-from-layers-to-services.es.md) separaba nueve piezas y salieron tres: los entornos de ejecución, los jobs y las conversaciones. El agente de las vistas previas ya nació con la forma nueva.
- Si la evaluación de un ticket necesita arrancar un entorno, se queda esperándolo. Debería desacoplarse con eventos.
- Diez casos de uso todavía dependen directamente de otros, contra la propia regla del proyecto. Tres son de tickets.
- El verificador de arquitectura lleva la cuenta de [510 infracciones](scripts/service/rulecheck/baseline.txt). Las nuevas se bloquean; esas siguen ahí.
- Con varios pull requests y la integración automática encendida, el primero que se integra puede cerrar el ticket con los otros abiertos. Viene apagada.
- Los flujos autónomos siguen en el código, apagados por defecto.
