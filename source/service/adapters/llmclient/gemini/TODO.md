# Gemini LLM adapter — backlog

Target for prod bridge: **Vertex Express** (`aiplatform.googleapis.com` + API key).
Long-term: **Vertex estándar** (project + location + service account). Not AI Studio.

Each item is atomic: one PR / one verify step.

## Done (Express bridge)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-01 | URL `{BASE}/v1/publishers/google/models/{model}:generateContent` | Unit: exact path; live smoke → 200 |
| GEM-02 | Default `BASE_URL` → `https://aiplatform.googleapis.com` | `TestDefaultConfig_VertexExpress` |
| GEM-03 | Auth `x-goog-api-key` (Express); AI Studio unsupported with Express keys | Live: Generative Language → 403 |
| GEM-04 | Default / tfvars model `gemini-2.5-flash` | Config + prod/stage tfvars |

## Next (parity)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-10 | Real SSE/stream via `:streamGenerateContent` + `OnContentDelta` (replace `emitDegradedStream`) | Integration: deltas arrive before final; cancel mid-stream |
| GEM-11 | `ModelLimits` from pricing catalog / known Gemini windows | Non-zero context window for seeded models |
| GEM-12 | Map Vertex finish/safety / blocked-candidate errors to port sentinels | Table tests for blocked + RESOURCE_EXHAUSTED |

## Later (leave Express)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-20 | Mode `express` \| `vertex`: Vertex URL `{loc}-aiplatform…/projects/{p}/locations/{loc}/publishers/google/models/{m}:…` | Fixture per mode |
| GEM-21 | Vertex auth via Bearer (SA / WIF), not API key | Request has `Authorization`; no `x-goog-api-key` |
| GEM-22 | Config: `PROJECT`, `LOCATION` (env / Secrets Manager / tfvars plain) | Missing fields fail fast at `New` |
| GEM-23 | Retire Express defaults once prod is on Vertex estándar | Boot without Express key; Vertex client registered |

## Out of scope here

- Secrets Manager upload of `EXTERNALS__GEMINI__API_KEY` (ops before `terraform apply`)
- Catalog seed / pricing rows (supabase)
- Choosing Express vs estándar as product policy (Express = bridge only)
