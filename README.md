# POC: Agente autónomo en Go (Anthropic / Gemini)

POC mínimo: **loop agente** + **cliente LLM** (Anthropic o Gemini) + **tool executor** + **context manager**.  
El modelo solo decide acciones; tu código las ejecuta.

## Estructura del proyecto

- **core**: `Action`, `Message`, `ContextManager`, `ParseAction`
- **adapters/anthropic**: cliente HTTP para la API de Claude
- **adapters/gemini**: cliente HTTP para la API de Gemini (por defecto **gemini-1.5-flash**; opcional `GEMINI_MODEL` para otro modelo)
- **adapters/system**: herramientas `ReadFile`, `WriteFile`, `RunCommand`, `ExecuteTool`
- **presentation**: `main.go` — loop del agente que ensambla todo

## Cómo ejecutar

Variable de entorno **`CODARA_LLM`** elige el proveedor: `claude-code` (por defecto), `anthropic`, `gemini` o `mock`. **Claude Code** es el director (solo razonamiento; la CLI ejecuta las acciones).

**Con Claude Code (por defecto) o Anthropic:**

```bash
export ANTHROPIC_API_KEY=sk-ant-...
go run ./presentation "Lista los archivos del directorio actual"
# Claude Code (director): CODARA_LLM=claude-code o por defecto
# Claude clásico: CODARA_LLM=anthropic
```

**Con Gemini (modelo gratuito):**

```bash
export GEMINI_API_KEY=your-key
export CODARA_LLM=gemini
go run ./presentation "Lista los archivos del directorio actual"
# o
CODARA_LLM=gemini ./agent "Crea un archivo hello.txt con contenido Hello World"
```

O desde `presentation/`:

```bash
cd presentation && go run . "tu tarea"
```

## Arquitectura

```
User task
   ↓
Send context to Claude
   ↓
Claude responde JSON: { "action": "read_file", "path": "main.go" }
   ↓
Go ejecuta tool → resultado vuelve al modelo
   ↓
Loop continúa hasta action: "done"
```

## Herramientas

| Tool         | JSON example |
|-------------|--------------|
| `read_file` | `{"action": "read_file", "path": "main.go"}` |
| `write_file`| `{"action": "write_file", "path": "x.txt", "content": "..."}` |
| `run_command` | `{"action": "run_command", "command": "ls -la"}` |
| `done`      | `{"action": "done"}` |

## Nivel PRO (próximos pasos)

- **Streaming**: no esperar respuesta completa; ir mostrando y decidiendo sobre chunks.
- **Structured tool calling**: usar tool-use nativo de la API (beta) con JSON schema.
- **Context pruning**: no mandar todo el historial; resumir o ventana deslizante.
- **Planning phase**: PLAN → EXECUTE → VERIFY antes de ejecutar herramientas.
