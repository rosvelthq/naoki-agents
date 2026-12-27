# 01. Un solo loop en vez de fases fijas

- **Estado:** adoptada.
- **Período:** marzo a mayo de 2026

## Contexto

El primer motor, `muttsu1`, pasaba cada pedido por seis fases: ingesta, exploración, síntesis, planificación, implementación y verificación. Cada una tenía sus instrucciones y sus límites. Se podía volver de la verificación a la planificación, pero como excepción.

Eso trajo dos problemas. Las fases finales necesitaban seguido algo de una anterior, y una pregunta simple hacía el mismo recorrido que un cambio grande.

## Decisión

Correr el agente como un solo loop abierto, `hatsu1`. El modelo elige el paso siguiente, llama herramientas cuando las necesita y avisa cuando terminó.

La segunda versión, `hatsu2`, agregó las protecciones que necesita un loop abierto:

- ejecución en paralelo cuando todas las llamadas son de solo lectura;
- detección de llamadas repetidas o que no avanzan;
- reintentos con espera exponencial ante errores transitorios del modelo y un límite de fallos repetidos con la misma herramienta y los mismos argumentos;
- compactación del contexto según los límites del modelo.

## Alternativas

- **Mantener las seis fases en línea.** Descartada por los dos problemas de arriba.
- **Que el agente pudiera moverse entre las fases con libertad.** No se construyó. Visto hoy, es la forma en que las fases habrían tenido sentido.

## Consecuencias

- El mismo loop sirvió después para el asistente, las sesiones y los tickets.
- El control pasó de la estructura a los límites: presupuestos, compactación y detección de estancamiento.
- Durante la transición se podía elegir el motor al arrancar, y `muttsu1` seguía siendo el predeterminado. El servicio que vino después se quedó con uno solo, `hatsu`, adaptado de `hatsu2`.
