# POC: Agente autónomo en Go (Anthropic / Gemini)

POC mínimo: **loop agente** + **cliente LLM** (Anthropic o Gemini) + **tool executor** + **context manager**.  
El modelo solo decide acciones; tu código las ejecuta.

## Estructura del proyecto

- **core**: `Message`, `ContextManager`, `ParseCall`, tipos de tools (`Call`, `Spec`, `Result`)
- **adapters/anthropic**: cliente HTTP para la API de Claude
- **adapters/gemini**: cliente HTTP para la API de Gemini (por defecto **gemini-3-flash-preview**; opcional `GEMINI_MODEL` para otro modelo)
- **adapters/system**: herramientas `read_file`, `write_file`, `edit_file`, `bash`, `done`, etc.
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
Send context to LLM
   ↓
LLM responde JSON: { "tool": "read_file", "params": { "path": "main.go" } }
   ↓
Go valida y ejecuta tool → resultado vuelve al modelo
   ↓
Loop continúa hasta tool: "done"
```

## Herramientas

Cada respuesta del director es un único objeto JSON con `tool` y `params`:

| Tool         | JSON example |
|-------------|--------------|
| `read_file` | `{"tool": "read_file", "params": {"path": "main.go"}}` |
| `write_file`| `{"tool": "write_file", "params": {"path": "x.txt", "content": "..."}}` |
| `bash`      | `{"tool": "bash", "params": {"command": "ls -la"}}` (opcional: `working_dir`) |
| `done`      | `{"tool": "done", "params": {"summary": "..."}}` |

## Nivel PRO (próximos pasos)

- **Streaming**: no esperar respuesta completa; ir mostrando y decidiendo sobre chunks.
- **Structured tool calling**: usar tool-use nativo de la API (beta) con JSON schema.
- **Context pruning**: no mandar todo el historial; resumir o ventana deslizante.
- **Planning phase**: PLAN → EXECUTE → VERIFY antes de ejecutar herramientas.
