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

## Funcionalidades implementadas

- **Native tool-use**: Anthropic y Gemini usan tool-use nativo de la API (JSON schema). Selección automática según `CODARA_LLM`.
- **Sliding context window**: `CODARA_CONTEXT_WINDOW=N` limita el historial de mensajes (default 40, 0=ilimitado).
- **User safety tools**: `ask_user`, `present_plan`, `show_diff` — el agente puede pedir confirmación antes de ejecutar acciones destructivas.
- **LSP integration**: `CODARA_LSP=1` habilita `goto_definition`, `find_references`, `get_hover`, `get_diagnostics`, `rename_symbol`.
- **MCP integration**: `CODARA_MCP=1` habilita `mcp_connect`, `mcp_list_tools`, `mcp_call_tool`. Opcionalmente `CODARA_MCP_CONFIG=path` para auto-conectar servidores. El formato de config es el estándar **mcpServers** (como VSCode, Claude Code y Cursor): objeto `mcpServers` con nombre → `{ "command", "args" }`. El proyecto incluye `mcp-config.json` con Supabase vía `npx -y mcp-remote <url>`. Ejecutar con `CODARA_MCP=1 CODARA_MCP_CONFIG=mcp-config.json`.
- **Claude Code CLI (CODARA_LLM=claudecode)**: por defecto se pasan `--tools ""` y `--strict-mcp-config` para que solo use las herramientas del app (las del prompt). Para permitir las herramientas/MCP propias de Claude Code: `CLAUDE_CODE_CLI_DISABLE_TOOLS=false` y/o `CLAUDE_CODE_CLI_DISABLE_MCP=false`.
- **Audit log**: `CODARA_AUDIT_LOG=1|stderr|path` genera log estructurado JSON.
- **Interactive CLI**: `presentation/cli` soporta sesión interactiva y one-shot (`-p "<task>"`).

## Próximos pasos

- **Streaming**: no esperar respuesta completa; ir mostrando y decidiendo sobre chunks.
- **Planning phase**: PLAN → EXECUTE → VERIFY antes de ejecutar herramientas.
