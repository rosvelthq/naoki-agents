# Crush — Sprint de una semana

Naoki ya tiene la arquitectura completa: dominio, puertos, adaptadores, pipeline de 6 fases, workers, worktrees, tool calling. Todo compila, todo conecta. Lo que falta es que sea inteligente.

Esta semana transformamos Naoki de un agente que ejecuta ciegamente a uno que evalúa, decide, escala y se recupera. Es la diferencia entre un script glorificado y un ingeniero autónomo.

---

## Día 1 — Refundación del core

Hoy rompemos las interfaces y las rehacemos bien. Todo deja de compilar y eso está perfecto.

La entidad **Project** entra al dominio. Un proyecto agrupa repositorios e issue trackers (relación 1:N en ambos casos), tiene su rama base y su configuración propia. Esto es lo que habilita que Naoki trabaje en múltiples codebases simultáneamente sin confundir contextos.

El **Job** se extiende con un tier de complejidad real (SIMPLE, STANDARD, COMPLEX) y un contador de escalación. Hoy todos los jobs usan el mismo modelo sin importar la dificultad del ticket. Después de este cambio, cada job sabe qué tan complejo es y cuántas veces ha fallado con cada tier.

El puerto **IssueTracker** se amplía para soportar labels, detección de cambio por relevancia y el estado "esperando clarificación". Hoy solo sabe si un issue cambió; después de esto sabe si el cambio importa.

Al final del día nada compila. Eso es intencional: un solo corte limpio es mejor que ir rompiendo cosas de a poco durante la semana.

---

## Día 2 — Persistencia y CLI

Todo lo que se diseñó ayer necesita un lugar donde vivir.

El **registry de proyectos** se implementa en SQLite: tablas para proyectos, repositorios e issue trackers con sus relaciones. El schema ya está diseñado en los drafts, esto es traducirlo a migraciones y al adaptador.

El schema de **jobs** se actualiza con los campos nuevos: tier de complejidad, contador de escalación, motivo de devolución.

El **CLI** de `naoki project` sale con los comandos básicos: crear proyecto, listar, ver detalle, eliminar, y los subcomandos para agregar y quitar repositorios e issue trackers. Son 9 operaciones, todas ya especificadas.

Al final del día todo vuelve a compilar y hay una forma concreta de registrar proyectos.

---

## Día 3 — Pipeline inteligente

Hoy Naoki aprende a pensar antes de actuar.

La **confianza como gate**: la fase de ingestion ya produce un score de 0 a 100, pero hoy ese número no controla nada. Después de este cambio, si la confianza es alta (80+) el pipeline avanza. Si es media (50-79) publica preguntas de clarificación en el tracker y espera. Si es baja (<50) devuelve el ticket pidiendo más contexto. Naoki deja de intentar resolver tickets que no entiende.

La **complejidad alimenta la selección de modelo**: en vez de usar siempre el mismo mapeo estático, el tier de complejidad que sale de ingestion determina qué modelo se usa en cada fase. Un ticket simple usa modelos baratos y rápidos. Uno complejo usa los más capaces. Esto optimiza costo y calidad al mismo tiempo.

La **escalación automática**: si un job falla N veces con su tier actual, sube al siguiente. SIMPLE falla dos veces, reintenta como STANDARD. STANDARD falla, sube a COMPLEX. COMPLEX falla, devuelve el ticket a un humano con un diagnóstico detallado de por qué no pudo resolverlo. Nunca des-escala dentro del mismo ticket.

La **devolución con contexto**: cuando Naoki devuelve un ticket, publica un comentario estructurado con lo que intentó, dónde se atascó y qué podría desbloquearlo. No es un "no pude", es un reporte útil para que un humano retome el trabajo.

---

## Día 4 — Detección de estancamiento y tests reales

Hoy Naoki aprende a reconocer que está atascado y a ejecutar tests de verdad.

La **detección de estancamiento** implementa dos patrones: spinning (el mismo error aparece dos o más veces seguidas, está dando vueltas en círculo) y sin progreso (hace cambios pero los resultados no mejoran en N iteraciones). Cuando detecta uno de estos patrones, prueba estrategias de recuperación en orden: simplificar el enfoque, probar un approach alternativo, buscar la causa raíz. Si nada funciona, termina temprano y devuelve el ticket con el diagnóstico.

La **ejecución de tests reales**: hoy la fase de verification solo revisa el código con el LLM, no ejecuta nada. Después de este cambio, el agent runner en verification usa `shell_exec` para correr los tests del proyecto y parsear si pasaron o no. La herramienta ya existe, solo hay que usarla. Naoki deja de opinar sobre si el código funciona y pasa a comprobarlo.

---

## Día 5 — Multi-proyecto y estabilización

Hoy todo se conecta.

El **worker multi-proyecto**: el workspace manager, el tool provider y el resolution engine se instancian con el contexto del proyecto correcto. Cuando llega un ticket, Naoki identifica a qué proyecto pertenece, usa el repositorio y la rama base correspondiente, y trabaja en un worktree aislado del proyecto correcto.

El **routing de tickets**: cada issue que llega del tracker se mapea al proyecto que le corresponde según su fuente. Un tracker puede alimentar un proyecto, o varios trackers pueden alimentar el mismo.

**Resume desde checkpoints**: si un job falla a mitad del pipeline, el worker puede retomarlo desde la última fase completada en vez de empezar de cero. El dominio ya lo soporta, hoy se conecta al worker.

**Limpieza de infraestructura**: se elimina la ruta hardcodeada de debug en el adaptador de DeepSeek y se ejecuta un smoke test end-to-end para validar el flujo completo.

---

## Qué cambia después de esta semana

| Antes | Después |
|-------|---------|
| Un solo repo, un solo tracker | Múltiples proyectos con routing automático |
| Todos los tickets usan el mismo modelo | Modelo seleccionado por complejidad del ticket |
| Si falla, falla y ya | Escala modelo automáticamente, reintenta, devuelve con diagnóstico |
| Procesa tickets ambiguos a ciegas | Evalúa confianza, pide clarificación o salta |
| No sabe si está atascado | Detecta estancamiento y prueba estrategias de recuperación |
| Verification solo opina | Ejecuta tests reales |
| Si se cae, empieza de cero | Retoma desde el último checkpoint |
| Devuelve tickets sin contexto | Comentario estructurado con lo intentado y sugerencias |

Naoki pasa de ser un agente que sigue instrucciones a uno que toma decisiones.
