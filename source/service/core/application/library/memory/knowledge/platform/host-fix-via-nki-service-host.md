---
key: recipe/host-fix-via-nki-service-host
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [preview, host-header, nki, environment, allowed-hosts]
evidence: [matrix-rails]
---
# Generic fix for host/origin rejection: pass ${nki.service.<slug>.host|url} into the workflow environment

When a framework rejects the preview hostname, the NAOKIFILE (not the repo) supplies it. Declare the routed service in IMAGE.PORTS and reference its public values in WORKFLOWS.ENVIRONMENT.VARIABLES:
```
IMAGE:
  PORTS:
    - "${nki.service.web.port}:3000"        # <edge port token>:<container port the app listens on>
WORKFLOWS:
  ENVIRONMENT:
    VARIABLES:
      APP_HOSTS: "${nki.service.web.host}"   # bare hostname
      APP_URL:   "${nki.service.web.url:-http://localhost:3000}"   # full public URL, with a local default
```
Use the .host form for allow-lists (Rails RAILS_DEVELOPMENT_HOSTS, a Django ALLOWED_HOSTS env var) and .url for base-URL settings (APP_URL, SITE_URL, CORS origins, OAuth redirect). The variable NAME must be one the project already reads; find it in its config/.env.example, do not invent one.
Values are resolved when the environment boots; a reference to an unknown slug is left verbatim (visible failure), and the default after `:-` applies outside of a routed deployment.
This is the same mechanism real multi-service projects use to point a front end at an API's public URL.
If the project offers no env hook for the allow-list, do not patch repository files: report it as a limitation in the explanation.
