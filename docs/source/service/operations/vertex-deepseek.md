# DeepSeek V4.1 Flash on Vertex MaaS

A DeepSeek connection with `PROJECT` and `LOCATION`, and no API key, selects
Vertex MaaS. Only `global` is accepted. Bootstrap shares Gemini's ADC token
factory, including WIF and ECS credential refresh; it does not copy that logic.
Each request obtains a bearer token from the token source.

Add these entries to the deployment's env map (merge `DEEPSEEK` into any
existing `EXTERNALS__LLMS_ENUM` list):

```hcl
"EXTERNALS__LLMS_ENUM"                     = "GEMINI,DEEPSEEK"
"EXTERNALS__LLMS__DEEPSEEK__ADAPTER"        = "deepseek"
"EXTERNALS__LLMS__DEEPSEEK__PROJECT"        = "YOUR_GCP_PROJECT"
"EXTERNALS__LLMS__DEEPSEEK__LOCATION"       = "global"
"EXTERNALS__LLMS__DEEPSEEK__DEFAULT_MODEL"  = "deepseek-v4.1-flash-maas"
```

Omit `EXTERNALS__LLMS__DEEPSEEK__API_KEY` and the legacy
`EXTERNALS__DEEPSEEK__API_KEY`; remove any existing credential binding for this
connection. Use the same deployed Google ADC/WIF setup as Gemini. No base URL
is needed: Vertex mode constructs
`https://aiplatform.googleapis.com/v1/projects/{PROJECT}/locations/global/endpoints/openapi`.
The adapter appends `/chat/completions` and sends
`deepseek-ai/deepseek-v4.1-flash-maas` as the wire model. Catalog and usage keep
`deepseek-v4.1-flash-maas`. Route it as `DEEPSEEK/deepseek-v4.1-flash-maas`.
This configuration does not change Naoki's selected default models.

Legacy `EXTERNALS__DEEPSEEK__PROJECT`, `LOCATION`, and `MODEL` or `DEFAULT_MODEL`
also work. An API key selects the existing native DeepSeek URL and auth path.

The catalog's `reasoning.default` controls Vertex thinking:

| Catalog default | Vertex request |
| --- | --- |
| absent | `"thinking":{"type":"disabled"}` |
| `LOW` | enabled by omitting `thinking` |
| `MEDIUM` | enabled by omitting `thinking` |
| `HIGH` | enabled by omitting `thinking` |

The endpoint supports on/off; levels do not select distinct reasoning budgets.
The seed defaults to `MEDIUM`. Native DeepSeek always keeps thinking disabled.
Vision is offered upstream only when the catalog marks the model as supporting
it; the adapter encodes URL and base64 image parts using OpenAI content arrays.
Usage separates cached input from uncached input and uses completion tokens as
reported, including reasoning tokens.

Apply `20261023000000_vertex_deepseek_and_gemini_flash_pricing.sql` before deploying
the pricing guard. It adds the MaaS model (750,000-token soft ceiling) and the
missing production Gemini 3.8 Flash model, with global USD pricing and the
January 2027 Gemini price transition. Existing global FX and credit rules apply.
Platform calls without a complete active billing quote are refused before any
adapter call. Actual organization BYOK credentials remain exempt. Chat/session
turns persist the visible pricing failure notice through their existing runner.
