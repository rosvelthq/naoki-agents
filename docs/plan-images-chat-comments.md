# Images in Chat and Comments

Soporte de imágenes en assistant chat, session chat (chat-as-ticket),
comentarios de tickets y renderizado desde links — con degradación segura
cuando el modelo no soporta visión.

> **Read-only.** Este documento es diseño, no implementación.

---

## Estado actual

### LLM y capabilities

1. El port `LLMMessage` solo transporta texto (`Content string`) —
   `source/service/core/ports/output/llmclient.go`.
2. Los mappers de OpenAI, Anthropic y Gemini serializan content blocks de
   texto/tool; **no hay bloques de imagen** en
   `adapters/llmclient/{openai,anthropic,gemini}/mapper.go`.
3. El catálogo `apv_llm_models` guarda pricing y `max_token_capacity`; **no
   hay flag de vision** — `supabase/migrations/20260818150929_appvars.sql`.
4. Resolución de modelo/provider:
   - Chat: `StrictProviderForModel` + `ResolveModel` (prefix `provider/model`
     obligatorio) — `llmregistry/provider.go`,
     `chat/.../send/library/modelresolver.go`.
   - Sessions/agentic: mismo strict client —
     `tickets/capabilities/sessions/library/history.go`.
   - Workers: heurística `ProviderForModel` — mismo archivo.

### Mensajes y persistencia

5. Todos los mensajes viven en `thr_messages`
   (`supabase/migrations/20260718064037_unify_threads_as_sot.sql`).
6. Assistant chat persiste `chat_content` JSONB con `UserContent{ text }` —
   `core/domain/chat/chat.go`, `chatrepository/postgresql/append_message.go`.
7. Session/agentic codifica user turns como prose de texto —
   `sessions/library/message_codec.go` (`EncodeUserProse`).
8. Comentarios DISCUSSION: `{ "message": "<text>" }` prose only —
   `tickets/resources/messages/create/create_message_execute.go`.
9. **No hay attachments** en OpenAPI ni en el schema de mensajes.

### Storage existente

10. `stg_buckets` / `stg_objects` + `ObjectStorageService` sirven avatars,
    logos y agent avatars — `services/storage/objectstorage/`,
    `core/domain/storageobject/constraints.go`.
11. Validación MVP: JPEG/PNG/WebP, 5 MiB, magic-byte sniff, buckets privados,
    signed URLs 15 min (D-27).
12. Upload es **client → API → bytes**; no hay fetch server-side de URLs
    externas en el path de storage.

### Frontend

13. Los tres surfaces de chat/comentarios renderizan markdown vía
    `workbench/src/lib/markdownSafe.ts` (marked + DOMPurify).
    `![](url)` externa ya se renderiza en UI; no hay picker de adjuntos.
14. `storageImages.ts` / `ImageManager.tsx` son solo para avatars/logos.

### Flujos cubiertos hoy (sin imágenes)

| Superficie | Send | History → LLM |
|---|---|---|
| Assistant chat | `chat/.../send/send_message_execute.go` | `send/library/historyloader.go` |
| Session chat | `tickets/capabilities/sessions/send/` | `sessions/library/message_codec.go` |
| Chat-as | Mismo thread `CHAT`, mismo pipeline session | Idem |
| Comentarios | `tickets/resources/messages/create/` | No LLM (solo UI) |
| Agentic @mention | `tickets/capabilities/agentic/send/` | Idem session codec |
| Preview en tracker | Markdown en thread SYSTEM — `ticketsexecution/publish/library/formatter.go` | No LLM |

---

## Respuestas de diseño

| Pregunta | Respuesta |
|---|---|
| ¿Tool, LLM directo, o ambos? | **Directo al LLM** para lectura/análisis (caso contexto). **Tool + servicio** solo para persistir como asset de app (caso 2). |
| ¿Una o múltiples imágenes? | **Múltiples** por mensaje (`attachments[]`, máx. configurable p.ej. 4). |
| ¿Dónde vive capability detection? | Columna `supports_vision` en `apv_llm_models` + servicio `services/llmcapabilities` consultado en preflight/send. |
| ¿Sin vision? | Send permitido; UI muestra thumbnail; LLM recibe placeholder textual explícito; agente responde que no puede analizar la imagen. |
| ¿VM/contexto del agente? | Caso contexto: signed URL efímera o base64 solo en el turno. Caso asset: bytes en workspace (`public/assets/...`) + `stg_objects` con prefix estable. |
| ¿Compatibilidad? | Campos nuevos opcionales; `Content` string se mantiene; providers sin vision degradan sin error. |

---

## Plan de implementación

### 1. Capabilities de vision en appvars

Generar migración vía CLI desde repo root:

```bash
supabase migration new llm_models_supports_vision
```

Agregar columna y seed conservador (solo modelos verificados en catálogo):

```sql
ALTER TABLE apv_llm_models
    ADD COLUMN supports_vision BOOLEAN NOT NULL DEFAULT false;
-- UPDATE por (provider, model) para gpt-4o, claude-sonnet-4-6, gemini-* vision, etc.
```

Extender dominio y loader:

```go
// core/domain/appvars/appvars.go
type LLMModel struct {
    // ...existing fields...
    SupportsVision bool
}
```

Nuevo servicio (2+ callers: chat, sessions, agentic):

```
core/application/services/llmcapabilities/
  llmcapabilities_service.go   // SupportsVision(ctx, modelID string) bool
  svc_supports_vision.go
```

Wire en `presentation/service/internal/bootstrap/composition/register.go`.
Fallback: `false` si el modelo no está en catálogo.

### 2. Extender el port LLM (backward compatible)

Archivo: `source/service/core/ports/output/llmclient.go`

```go
type LLMContentPart struct {
    Type      string // "text" | "image"
    Text      string
    ImageURL  string // signed URL (preferido)
    ImageB64  string // fallback inline
    MediaType string // image/jpeg | image/png | image/webp
}

type LLMMessage struct {
    Role             LLMMessageRole
    Content          string           // legacy: texto plano
    ContentParts     []LLMContentPart // nuevo; vacío → usar Content
    ToolCalls        []LLMToolCall
    ReasoningContent string
}
```

Regla: si `len(ContentParts)==0`, adapters usan `Content` como hoy.

### 3. Mappers multimodal por provider

Solo cuando `llmcapabilities.SupportsVision(model)` es true:

| Adapter | Cambio |
|---|---|
| `adapters/llmclient/openai/mapper.go` | `content` array: `{type:text}` + `{type:image_url}` |
| `adapters/llmclient/anthropic/mapper.go` | blocks `text` + `image` (base64 + media_type) |
| `adapters/llmclient/gemini/mapper.go` | `parts[].inlineData` |
| `adapters/llmclient/deepseek/mapper.go` | Ignorar image parts; solo `Content` |
| `adapters/llmclient/mock/` | Ignorar image parts |

Servicio compartido para resolver bytes → URL/base64 en send-time:

```
core/application/services/llmcapabilities/  (o library/ en send flows)
  svc_resolve_image_parts.go  // objectId → SignedURL / base64
```

### 4. Schema — attachments en mensajes

Migración CLI:

```bash
supabase migration new thr_message_attachments
```

```sql
CREATE TABLE thr_message_attachments (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID NOT NULL REFERENCES org_organizations(id),
    message_id      UUID NOT NULL REFERENCES thr_messages(id) ON DELETE CASCADE,
    object_id       UUID NOT NULL REFERENCES stg_objects(id),
    purpose         TEXT NOT NULL CHECK (purpose IN ('context', 'asset')),
    position        INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX thr_message_attachments_message_idx
    ON thr_message_attachments (message_id, position);
```

- `context`: adjunto para análisis; elegible para reaper (TTL).
- `asset`: promovido para uso en la app; sin TTL.

Extender tipos de dominio:

```go
// core/domain/chat/chat.go
type UserContent struct {
    Text        string              `json:"text"`
    Attachments []MessageAttachment `json:"attachments,omitempty"`
}

type MessageAttachment struct {
    ObjectID    string `json:"objectId"`
    ContentType string `json:"contentType"`
    Purpose     string `json:"purpose,omitempty"` // "context" | "asset"
}
```

Port: `core/ports/output/messageattachmentrepository.go` +
`adapters/repositories/messageattachmentrepository/postgresql/`.

### 5. Upload de imágenes (reutilizar storage existente)

Nuevo use case org-scoped:

```
core/application/usecases/threads/resources/attachments/upload/
  upload_attachment_command.go
  upload_attachment_execute.go
  upload_attachment_response.go
  upload_attachment_usecase.go
```

Flujo (mismo patrón que avatars — `handlers/orgstorage/handler.go`):

1. `http.MaxBytesReader` + `storageobject.ReadValidatedImage`.
2. `ObjectStorageService.Store` → bucket org, prefix `attachments/{thread_id}/`.
3. Devolver `{ objectId, signedUrl }` (D-27).

Handler + ruta en `adapters/httpapi/platform/routes.go`:

```
POST /v1/threads/{threadId}/attachments
```

ACL: `orgMw` + acceso al thread (membership / creator según tipo).

OpenAPI: extender `docs/openapi.yaml`.

### 6. Send flows — aceptar attachmentIds

Extender request bodies (additive, optional):

```json
{ "content": "...", "attachmentIds": ["uuid", ...], "model": "openai/gpt-4o" }
{ "message": "...", "attachmentIds": ["uuid", ...] }
```

| Use case | Archivo |
|---|---|
| Assistant chat send | `chat/.../send/send_message_execute.go` |
| Session send | `tickets/capabilities/sessions/send/send_session_execute.go` |
| Agentic send | `tickets/capabilities/agentic/send/send_agentic_execute.go` |
| Comentario create | `tickets/resources/messages/create/create_message_execute.go` |

Lógica compartida en servicio:

```
core/application/services/messageattachments/
  svc_validate_and_link.go   // verifica org + uploader + count max
  svc_to_llm_parts.go        // vision → parts; no vision → placeholder
```

Placeholder sin vision (ejemplo):

```
[Imagen adjunta (objectId=…). El modelo openai/gpt-4o-mini no soporta visión; no puedo analizar su contenido visual.]
```

System hint prepend (solo cuando hay attachments + !vision) en
`sessions/library/history.go` y `chat/.../send/library/system_prompt.go`.

### 7. History loaders — rehydrate con imágenes

| Loader | Archivo | Cambio |
|---|---|---|
| Assistant chat | `chat/.../send/library/historyloader.go` | `UserContent.Attachments` → `ContentParts` o placeholder |
| Session/agentic | `sessions/library/message_codec.go` | `EncodeUserMessage(text, attachments)`; `DecodeMessage` reconstruye |
| List API | `tickets/.../messages/list/list_messages_execute.go` | Incluir `attachments[]` con signed URLs fresh |

Persist assistant chat — `chatrepository/postgresql/append_message.go`:
guardar `attachments` dentro de `chat_content` JSONB.

### 8. Caso 2 — asset en la app

Servicio cross-module:

```
core/application/services/storage/attachmentpromote/
  attachmentpromote_service.go
  svc_promote.go
```

Trigger: instrucción explícita del usuario ("usa este logo", etc.) detectada
por el agente, o acción explícita en UI ("Guardar en proyecto").

Flujo:

1. Copiar objeto de `attachments/{thread_id}/` → `assets/{project_id}/{object_id}`.
2. Actualizar `thr_message_attachments.purpose = 'asset'`.
3. Tool de session (workspace activo):

```
library/tools/namespaces/fs/saveattachment/
  save_attachment.go  // objectId + destPath → write bytes en VM
```

El agente escribe en workspace vía `fswritefile` con path estable
(`public/assets/logo.png`). El código generado referencia path relativo o
asset route interno — **nunca** URL externa ni signed URL con TTL corto.

Wire tool en `sessionagent/svc_tools.go` (sessions/chat-as only).

### 9. Frontend — upload y render

| Componente | Cambio |
|---|---|
| `workbench/src/lib/storageImages.ts` | Extender o nuevo `threadAttachments.ts` — upload a `/v1/threads/{id}/attachments` |
| `AppChatConversationPage.tsx` | File picker + preview thumbnails en composer |
| `AppSessionPage.tsx` | Idem |
| `TicketDiscussionSection.tsx` | Idem + inline render en bubbles |
| Nuevo `AttachmentGallery.tsx` | Thumbnails con signed URL refresh |
| `markdownSafe.ts` | Sin cambio para links externos; gallery para uploads propios |

Comentarios con `![](https://externo...)`: render UI existente; **no**
fetch server-side en v1 (SSRF).

### 10. Seguridad

Reutilizar reglas existentes (`storageobject/constraints.go`):

| Control | Implementación |
|---|---|
| MIME + tamaño | JPEG/PNG/WebP, 5 MiB, magic-byte sniff |
| content_type persistido | Valor sniffed, no header del cliente |
| Acceso | Org bucket privado; signed URL 15 min; verificar membership al mint |
| URLs externas | UI: DOMPurify (ya). LLM: no fetch en v1 |
| SSRF (v2) | Si se añade fetch: `core/domain/web/safenet/safenet.go` |
| Metadatos | Guardar: type, size, checksum, uploaded_by. **No** EXIF/GPS/filename |
| Ephemeral vs asset | Reaper (`adapters/workers/storagereaper/`) solo prefix `attachments/`; extender allowlist |
| Imágenes visibles al modelo, no persistidas como asset | `purpose=context` + TTL reaper; no copiar a repo |

### 11. Tests

| Archivo | Qué |
|---|---|
| `storageobject/constraints_test.go` | Ya cubre MIME; sin cambio |
| `services/llmcapabilities/svc_supports_vision_test.go` | Catálogo true/false/unknown |
| `services/messageattachments/svc_to_llm_parts_test.go` | Vision → parts; no vision → placeholder |
| `chat/.../send/library/historyloader_test.go` | Round-trip con attachments |
| `sessions/library/message_codec_test.go` | Encode/decode con attachments |
| OpenAPI / handler tests | Upload + send con attachmentIds |

### 12. Flow docs (post-implementación)

Crear/actualizar bajo `docs/source/service/flows/`:

- `assistant-chat-send.md` — body con `attachmentIds`
- `tickets/create-thread-message.md` — idem
- Nuevo `threads/upload-attachment.md`

---

## Archivos tocados

| Archivo / área | Cambio |
|---|---|
| `supabase/migrations/*_llm_models_supports_vision.sql` | Columna `supports_vision` + seed |
| `supabase/migrations/*_thr_message_attachments.sql` | Tabla de enlace |
| `core/domain/appvars/appvars.go` | `SupportsVision` en `LLMModel` |
| `core/domain/chat/chat.go` | `UserContent.Attachments` |
| `core/ports/output/llmclient.go` | `LLMContentPart`, `ContentParts` |
| `core/ports/output/messageattachmentrepository.go` | Nuevo port |
| `services/llmcapabilities/` | Capability lookup |
| `services/messageattachments/` | Validar, link, resolver LLM parts |
| `services/storage/attachmentpromote/` | Caso asset |
| `adapters/llmclient/{openai,anthropic,gemini}/mapper.go` | Bloques de imagen |
| `adapters/repositories/messageattachmentrepository/postgresql/` | Nuevo adapter |
| `usecases/threads/resources/attachments/upload/` | Upload use case |
| `usecases/chat/.../send/send_message_execute.go` | attachmentIds |
| `usecases/tickets/capabilities/sessions/send/` | attachmentIds |
| `usecases/tickets/capabilities/agentic/send/` | attachmentIds |
| `usecases/tickets/resources/messages/create/` | attachmentIds |
| `chat/.../send/library/historyloader.go` | Parts / placeholder |
| `sessions/library/message_codec.go` | Encode/decode attachments |
| `library/tools/namespaces/fs/saveattachment/` | Tool caso asset |
| `sessionagent/svc_tools.go` | Wire saveattachment |
| `adapters/httpapi/platform/routes.go` | POST attachments |
| `adapters/httpapi/platform/docs/openapi.yaml` | Schemas + endpoint |
| `adapters/workers/storagereaper/reaper.go` | Prefix `attachments/` |
| `workbench/src/...` | Upload UI + AttachmentGallery |
| `docs/source/service/flows/` | Flow docs |

**Sin cambios v1:** agent loop engine (`services/agentloop/`), job workers
batch, billing plates, RBAC base.

---

## Resultado

### Assistant chat — modelo con vision

**Antes:** solo texto; imagen ignorada o imposible de adjuntar.

**Después:**

```
Usuario: [adjunta mockup.png] "¿Qué colores usarías aquí?"
→ UI: thumbnail inline
→ LLM (gpt-4o): recibe image part + texto
→ Agente: analiza colores del mockup
→ Persistido: chat_content { text, attachments: [{ objectId, contentType }] }
```

### Assistant chat — modelo sin vision

**Después:**

```
Usuario: [adjunta mockup.png] "¿Qué colores usarías?"
→ UI: thumbnail inline (signed URL)
→ LLM: Content = "[Imagen adjunta… El modelo X no soporta visión…]" + texto
→ Agente: "No puedo ver la imagen con el modelo actual. Describe los colores
   que buscas o cambia a un modelo con visión (p.ej. openai/gpt-4o)."
```

### Session chat / chat-as — asset en la app

**Después:**

```
Usuario: [adjunta logo.png] "Usa este logo en el header"
→ Agente detecta intent asset
→ promote → assets/{project_id}/{object_id}
→ save_attachment tool → public/assets/logo.png en workspace
→ Código: <img src="/assets/logo.png" /> (path estable, no URL externa)
```

### Comentario con link externo

**Después (sin cambio de fetch):**

```
Usuario: "Mira esto: ![screenshot](https://example.com/img.png)"
→ UI: render markdown con imagen (DOMPurify)
→ Agente (si @mention): solo ve el markdown texto; no fetch de la URL
→ v2 opcional: fetch interno solo para URLs de stg_objects propias
```

---

## Limitaciones

- **v1 solo imágenes raster** (JPEG/PNG/WebP, 5 MiB) — misma política que
  avatars (D-21). PDFs/docs en epic posterior.
- **No fetch de URLs externas para LLM** en v1 — riesgo SSRF; el agente no
  "ve" imágenes embebidas solo por markdown link externo.
- **Metering de tokens de imagen** puede subcontar en v1 — extender
  `orc_llm_usage_*` en fase posterior.
- **Workers batch** (evaluación, ejecución, code review) quedan fuera — solo
  flujos interactivos (chat, session, agentic, comentarios).
- **Assistant chat** sigue read-only — caso asset requiere session/chat-as con
  workspace activo.
- **Mock LLM** ignora image parts — útil para dev sin API key.
- **Reaper TTL** para `attachments/` context debe calibrarse (p.ej. 7 días)
  para no borrar history reciente reutilizable.

---

## Orden de PRs sugerido

1. `feat/images-capabilities` — appvars + servicio + port LLM (sin UI)
2. `feat/images-upload` — upload endpoint + schema attachments
3. `feat/images-send-chat` — assistant chat send + render
4. `feat/images-send-sessions` — session/agentic + history rehydrate
5. `feat/images-comments` — comentarios DISCUSSION + gallery UI
6. `feat/images-asset-promote` — caso 2 + tool workspace

Cada PR sigue `docs/contributing/` (branch `<type>/<short-description>`,
un cambio lógico por PR).
