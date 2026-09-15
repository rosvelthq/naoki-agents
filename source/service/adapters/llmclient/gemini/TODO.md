# Gemini LLM adapter — backlog

Target for prod: **Vertex regional** (`{loc}-aiplatform.googleapis.com` + Bearer ADC) via connection profiles.  
Express (`aiplatform.googleapis.com` + API key) remains a regression profile.

Each item is atomic: one PR / one verify step.

## Done (Express bridge)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-01 | URL `{BASE}/v1/publishers/google/models/{model}:generateContent` | Unit: exact path; live smoke → 200 |
| GEM-02 | Default `BASE_URL` → `https://aiplatform.googleapis.com` | `TestDefaultConfig_VertexExpress` |
| GEM-03 | Auth `x-goog-api-key` (Express); AI Studio unsupported with Express keys | Live: Generative Language → 403 |
| GEM-04 | Default / tfvars model `gemini-2.5-flash` | Config + prod/stage tfvars |

## Done (W3807 — regional + caps)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-20 | Profiles `express` \| `regional`: regional URL `/v1/projects/{p}/locations/{loc}/publishers/google/models/{m}:…` | `TestResolveProfile_*`, `TestRegional_URLAuthAndThinkingBody` |
| GEM-21 | Regional auth Bearer (AccessToken / TokenSource / ADC); no `x-goog-api-key` | Same regional test |
| GEM-22 | Config `PROJECT` + `LOCATION` (fail fast if only one set) | `TestResolveProfile_PartialRegionalRejected` |

## Next (parity)

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-10 | Real SSE/stream via `:streamGenerateContent` + `OnContentDelta` (replace `emitDegradedStream`) | Integration: deltas arrive before final; cancel mid-stream |
| GEM-11 | `ModelLimits` from pricing catalog / known Gemini windows | Non-zero context window for seeded models |
| GEM-12 | Map Vertex finish/safety / blocked-candidate errors to port sentinels | Table tests for blocked + RESOURCE_EXHAUSTED |

## Later

| ID | Change | Verify |
| -- | ------ | ------ |
| GEM-23 | Retire Express defaults once prod is on Vertex regional | Boot without Express key; regional connection registered |

## Out of scope here

- Secrets Manager upload of API keys / WIF binding (ops)
- Stage cutover tfvars (needs PROJECT/LOCATION knobs — do not invent)
- Claude@Vertex (`anthropic_messages` profile)
