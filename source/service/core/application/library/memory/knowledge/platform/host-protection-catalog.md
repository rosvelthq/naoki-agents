---
key: recipe/host-protection-catalog
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [rails, django, vite, next, host-header, allowed-hosts, preview, 403]
evidence: [matrix-rails]
---
# Frameworks that reject unknown Host headers on the preview URL (Rails observed; Django/Vite/Next from docs)

The preview is served on a public hostname the framework has never seen, so a dev server may answer 4xx even though it listens correctly. Symptom: smoke passes, the browser shows a "blocked/not allowed" page. Fix through the environment of the workflow, never by editing the customer's repo (see the generic host fix note).

- Rails (OBSERVED, 403 "Blocked hosts"): config.hosts / HostAuthorization. Env: RAILS_DEVELOPMENT_HOSTS=<host> (from Rails docs; not yet verified in a run).
- Django (DOCS, not observed): ALLOWED_HOSTS rejects unknown Host with 400 "Invalid HTTP_HOST header" when DEBUG is off, and in DEBUG only localhost is accepted when the list is empty. Works only if settings.py reads an env var (look for `os.environ`/`env(` near ALLOWED_HOSTS) and then set that variable. If settings hard-code it, say it needs a repo change.
- Vite >= 5.4.12/6.0.9 (DOCS, not observed): server.allowedHosts rejects unknown hosts with "Blocked request. This host is not allowed". Config-driven; if vite.config reads an env var use it; Vite also honours the env var __VITE_ADDITIONAL_SERVER_ALLOWED_HOSTS (recalled from the Vite changelog, unverified).
- Next.js dev (DOCS, not observed): allowedDevOrigins only warns/blocks cross-origin requests to /_next dev resources (HMR); pages still render.
Check the framework's behavior with `curl -H "Host: example.test" http://localhost:$PORT/` inside SETUP/RUN smoke if unsure: a 4xx for an arbitrary Host proves host protection.
Matrix runs: Django, Vite and Next previews booted; only Rails was verified to answer 403.
