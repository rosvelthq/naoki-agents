---
key: faq/faq-nki-service-values
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [naokifile, assistant]
tags: [nki, service, url, port, host, environment, multi-service]
evidence: [matrix-rails]
---
# How ${nki.service.<slug>.*} platform values work: declare in IMAGE.PORTS, use in WORKFLOWS.ENVIRONMENT.VARIABLES

A service is declared by naming a slug in IMAGE.PORTS: `"${nki.service.<slug>.port}:<container port>"`. The left side is the platform's edge port token, the right side is the port the process listens on inside. Then any NAOKIFILE in the same environment group can read:
- `${nki.service.<slug>.url}` public browser URL of that service (https, platform hostname)
- `${nki.service.<slug>.host}` / `.port` the public hostname / edge port
- `.net_url` / `.net_host` / `.net_port` the internal address between containers of the group (`http://<slug>:<container port>`)
Syntax details: `${nki.service.web.url:-http://localhost:8080}` gives a default that applies when no routed environment provides the value; the canonical spelling `${NKI__SERVICE__WEB__URL}` is equivalent. Dashes in slugs stay dashes in the sugar form.
Typical uses: a front end's API base URL (VITE_*_URL, SUPABASE_URL), the site's own public URL (SITE_URL, APP_URL), allow-lists of hosts, CORS/OAuth redirect URLs. A reference to an unknown slug is left verbatim and will show up as a visible failure; resolution happens when the environment boots, not at build time, so do not use these values in IMAGE.BUILD steps.
For a single-service repo without these needs, a plain `PORTS: ["3000"]` is enough.
