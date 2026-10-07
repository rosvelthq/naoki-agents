---
key: recipe/rails-blocked-hosts
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [rails, ruby, host-authorization, preview, 403]
evidence: [matrix-rails]
---
# Rails preview answers 403 'Blocked hosts': allow the preview host via RAILS_DEVELOPMENT_HOSTS

OBSERVED: the Rails app boots and listens on 0.0.0.0:$PORT, smoke passes, but opening the preview returns 403 with the page "Blocked hosts: <preview-host>". Cause: Rails' HostAuthorization middleware (config.hosts) in development only accepts localhost/IPs and rejects the preview hostname. This is not a binding problem; do not change -b.

Fix without touching the repo: put the preview host in the environment of the workflow.
```
IMAGE:
  PORTS:
    - "${nki.service.web.port}:3000"
WORKFLOWS:
  ENVIRONMENT:
    VARIABLES:
      RAILS_DEVELOPMENT_HOSTS: "${nki.service.web.host}"
```
${nki.service.<slug>.host} is the public hostname of that routed service (no scheme); see the nki.service FAQ. RAILS_DEVELOPMENT_HOSTS is a comma-separated list read by Rails (known from the Rails guides/source, not yet verified by a matrix run; the fix is the next thing to test). Alternative if the app reads it from its own config: whatever env var config/environments/development.rb mentions near `config.hosts`.
Do not use `config.hosts.clear` via a patched file: customer repos are not edited by Naoki.
Verify: GET the preview URL returns the app's page (200/302), not 403.
