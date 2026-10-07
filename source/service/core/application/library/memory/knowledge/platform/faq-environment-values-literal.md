---
key: faq/faq-environment-values-literal
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [naokifile]
tags: [environment, variables, shell, expansion, env]
evidence: [matrix-express-pg, matrix-kotlin-spring]
---
# ENVIRONMENT.VARIABLES values are literal: no shell expansion or ${VAR:-default} outside nki values

Values under IMAGE.ENVIRONMENT.VARIABLES and WORKFLOWS.ENVIRONMENT.VARIABLES are passed as-is to processes. Observed: `DATABASE_URL: "${DATABASE_URL:-postgres://postgres:postgres@127.0.0.1:5432/guestbook}"` reached the app as that exact text and db:setup failed ("DATABASE_URL is: ${DATABASE_URL:-...}" in the log). Only ${nki.service.<slug>.*} references are interpolated (see that note).

Do:
- write the final value: `DATABASE_URL: "postgres://postgres:postgres@localhost:5432/guestbook"`;
- use `${PORT:-3000}` only inside RUN/SETUP command strings, which are executed by a shell;
- put PATH-like variables in full (`PATH: "/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"`), there is no `$PATH` expansion to append;
- set variables that must exist for SETUP and RUN under WORKFLOWS.ENVIRONMENT; IMAGE.ENVIRONMENT applies to the image/build/VERIFY steps (Rust/Go toolchains needed it in both places).
Resource knobs live in the same block as fields, not variables: `WORKFLOWS.ENVIRONMENT.MEMORY: "4Gi"`, `CPU: "2"`, and durations need units (TIMEOUT: "600s"; plain "600" fails validation with "missing unit in duration").
