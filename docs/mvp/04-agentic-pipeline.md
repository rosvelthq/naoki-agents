# 04 — Agentic Pipeline

## Visión general

El pipeline es una **máquina de estados de alto nivel** donde cada fase es una etapa explícita. Cada etapa puede ejecutar su propio mini-loop agéntico si lo necesita. No es un loop amorfo único; es un pipeline observable, depurable y controlable.

## Fases

```
 ┌─────────┐    ┌─────────────┐    ┌──────────┐    ┌──────────────┐
 │ Ingesta │───→│ Exploración │───→│ Síntesis │───→│Planificación │
 └─────────┘    └─────────────┘    └──────────┘    └──────┬───────┘
                                                          │
                      ┌───────────────────────────────────┘
                      ▼
              ┌───────────────┐    ┌──────────────┐
              │Implementación │───→│ Verificación │
              └───────────────┘    └──────┬───────┘
                                          │
                                   ┌──────┴──────┐
                                   ▼             ▼
                                 PASS          FAIL
                                   │             │
                                   ▼             ▼
                                 Done    Planificación*
```

*\*En casos excepcionales, una falla grave puede redirigir a Exploración.*

### Fase 1: Ingesta

**Modelo**: ninguno o ligero.

**Objetivo**: estructurar el input.

**Acciones:**
- Parsear la tarea/issue.
- Identificar: objetivo, contexto, archivos relevantes, restricciones.
- Construir `IssueContext`.

**Output**: `IssueContext`

**Regla**: no se invoca un modelo pesado aquí. Es parsing y estructuración.

### Fase 2: Exploración

**Modelo**: ligero.

**Ejemplos de modelo**: DeepSeek Chat, GPT-4o mini, Qwen2.5 7B, modelo local pequeño.

**Objetivo**: explorar el workspace antes de tomar decisiones.

**Acciones posibles:**
- Listar archivos.
- Abrir y leer archivos.
- Buscar símbolos.
- Entender la arquitectura del proyecto.

**Output**: `ExplorationNotes`

**Regla crítica**: el modelo **no debe proponer solución** en esta fase. Solo observa y reporta.

**Loop interno**: sí, el modelo puede hacer múltiples iteraciones de tool calling para explorar.

### Fase 3: Síntesis del problema

**Modelo**: ligero o mediano.

**Objetivo**: convertir la exploración en una definición clara del problema.

**Output**: `ProblemSummary` (summary, root cause hypothesis, files involved, constraints).

**Regla**: no se escribe código todavía.

### Fase 4: Planificación

**Modelo**: mediano.

**Ejemplos de modelo**: DeepSeek Reasoner, GPT-4o, Claude Sonnet.

**Objetivo**: generar un plan de cambios determinístico y verificable.

**Output**: `SolutionPlan` (lista ordenada de pasos: modificar archivo X, agregar función Y, actualizar interfaz Z, agregar test T).

**Regla**: cada paso debe ser concreto y ejecutable. No se acepta ambigüedad.

### Fase 5: Implementación

**Modelo**: pesado.

**Ejemplos de modelo**: DeepSeek Coder, Claude Sonnet, GPT-4.1.

**Objetivo**: ejecutar el plan paso a paso.

**Acciones:**
- Editar archivos.
- Crear archivos.
- Refactorizar código.

**Regla crítica**: el modelo **no decide el plan**, solo lo ejecuta. Si encuentra un impedimento grave, lo reporta para re-planificación.

**Loop interno**: sí, con tool calling para ediciones iterativas.

**Output**: cambios aplicados en el worktree.

### Fase 6: Verificación

**Modelo**: ligero o mediano.

**Objetivo**: revisar los cambios y confirmar que cumplen el plan.

**Acciones:**
- Revisar el patch generado.
- Detectar errores evidentes.
- Confirmar que cada paso del plan se ejecutó.
- Ejecutar tests si existen.

**Output**: `VerificationResult` (PASS/FAIL + issues encontrados).

### Fase 7: Iteración

Si la verificación falla:

```
Verificación (FAIL) → Planificación → Implementación → Verificación
```

No se vuelve a Exploración a menos que sea estrictamente necesario (e.g. se descubrió que el contexto inicial era incorrecto).

## Modelo por fase

| Fase | Tipo de pensamiento | Tier de modelo |
|------|--------------------|-----------------| 
| Ingesta | Parsing / estructuración | Ninguno o ligero |
| Exploración | Observación amplia, barata | Ligero |
| Síntesis | Razonamiento sobre contexto | Ligero / Mediano |
| Planificación | Razonamiento profundo | Mediano |
| Implementación | Precisión técnica | Pesado |
| Verificación | Revisión / validación | Ligero / Mediano |

### Selección de modelo

- **Preconfigurado por rol**: cada fase tiene un tier de modelo asignado por defecto.
- **Dinámico por complejidad**: la complejidad del issue puede elevar el tier de una fase (e.g. un issue particularmente complejo podría usar modelo mediano para exploración).
- **El proveedor es independiente del tier**: un tier "mediano" puede ser DeepSeek Reasoner o GPT-4o según la configuración activa.

## Loop agéntico (AgentRunner)

Cada fase que necesita interacción con el LLM ejecuta un loop agéntico:

```
┌─────────────────────────────────────────┐
│              AgentRunner Loop            │
│                                         │
│  System Prompt (base + fase)            │
│           │                             │
│           ▼                             │
│  ┌─────────────┐                        │
│  │ Send prompt  │◄──────────────┐       │
│  └──────┬──────┘                │       │
│         ▼                       │       │
│  ┌─────────────┐                │       │
│  │  LLM response│               │       │
│  └──────┬──────┘                │       │
│         ▼                       │       │
│  ┌─────────────┐     ┌──────────┴─┐    │
│  │ Has tool_call│──Y─→│Execute tool │    │
│  └──────┬──────┘     └──────┬─────┘    │
│         │ N                  │          │
│         ▼                   Result      │
│  ┌─────────────┐             │          │
│  │  Final answer│◄───────────┘          │
│  └─────────────┘  (feed back to LLM)   │
│                                         │
└─────────────────────────────────────────┘
```

### Protocolo de tool calling

**ReAct + JSON**. El LLM decide la acción, la expresa como JSON con nombre de tool y argumentos, el sistema la ejecuta y devuelve el resultado al LLM para la siguiente iteración.

> **Decisión abierta**: el schema exacto del formato ReAct+JSON no está definido. Ver [06-open-decisions.md](./06-open-decisions.md#react-json-format).

### Límites del loop

| Parámetro | Descripción | Valor por defecto |
|-----------|-------------|-------------------|
| Max iteraciones | Máximo de ciclos prompt→response por fase | Configurable, alto |
| Max tool retries | Reintentos por fallo de tool | 2 |
| Timeout por llamada LLM | Tiempo máximo por request al modelo | Configurable |
| Timeout por ejecución de tool | Tiempo máximo por tool | Configurable |
| Timeout por fase | Tiempo máximo para completar una fase | Configurable |
| Token budget por job | Máximo de tokens consumibles por job | Configurable |

### Manejo de errores en el loop

**Fallo de tool:**
1. Se devuelve el error estructurado al LLM.
2. El LLM puede corregir e intentar de nuevo.
3. Máximo 2 reintentos por tool call.
4. Si persiste, se escala o se falla la fase.

**LLM devuelve respuesta inválida:**
1. Validación estructural de la salida.
2. Si falla: retry con el mismo modelo.
3. Si persiste: escalar a modelo superior o cambiar proveedor (si hay fallback).
4. Si no se recupera: marcar job como `failed` o `returned`.

## System Prompts

Cada fase tiene:
1. **Prompt base compartido**: reglas globales del agente, identidad, restricciones generales.
2. **Prompt específico de fase**: instrucciones, formato de salida esperado, restricciones de la fase.

> **Decisión abierta**: los templates de system prompts no están diseñados aún. Ver [06-open-decisions.md](./06-open-decisions.md#system-prompts).

## Manejo de contexto

El contexto entre iteraciones del loop usa un enfoque híbrido:

1. **Últimas iteraciones**: se conservan intactas (mensajes recientes del LLM y resultados de tools).
2. **Resumen estructurado**: progreso previo se condensa en un resumen.
3. **Artefactos preservados**: plan actual, resultados de tools relevantes, errores y decisiones tomadas se mantienen por separado.

No se acumula todo el historial sin control (no escala). No se trunca sin resumen (rompe continuidad).

Para el MVP, se usa **resumen incremental + selección explícita de contexto relevante**. RAG queda fuera del MVP.

## Persistencia y resumibilidad

El pipeline persiste **checkpoints operativos** en cada transición de fase:
- Fase actual.
- Plan vigente.
- Decisiones importantes.
- Últimos errores.
- Outputs relevantes de tools.

Si el proceso se interrumpe, puede retomarse desde el último checkpoint sin reiniciar desde cero.
