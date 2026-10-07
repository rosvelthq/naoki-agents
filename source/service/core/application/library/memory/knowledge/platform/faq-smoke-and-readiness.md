---
key: faq/faq-smoke-and-readiness
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [naokifile]
tags: [smoke, readiness, preview, run, setup, ports]
evidence: [matrix-next-plain, matrix-pnpm-monorepo, matrix-fastapi-compose]
---
# How smoke and readiness work: SETUP, then RUN, then wait for the first IMAGE.PORTS port on all interfaces

A NAOKIFILE is checked in order: validate -> build IMAGE.BUILD -> VERIFY -> smoke -> preview boot. Failures are returned to you as `retryable_failure (<stage>)` with the failing command and a log tail; fix and call set_naokifile again.

Smoke runs WORKFLOWS.SCRIPTS.SETUP steps in order, then starts RUN in the background and waits until the preview port is listening. The preview port is the FIRST entry of IMAGE.PORTS (default 8080) and is exported to your commands as $PORT. Listening only on loopback fails with a message like "the app listens on 127.0.0.1:5173 only; bind it to 0.0.0.0". RUN exiting before the port listens fails with "RUN exited with code N before listening on port P", with its log tail.
Readiness for the real preview is the same check: a process that is merely "running" is not ready; it must listen on 0.0.0.0:<port>.
Consequences: SETUP must finish by itself (no servers in the foreground; start background services such as a database with `service ... start`); RUN must stay in the foreground; the first matching build is slow (JVM, Rails, compiles) and that is normal. Do not use `sleep`, `tail -f`, `true` or echo as a RUN placeholder; it fails the check. Missing tools show as exit 127 ("command not found"): fix them in IMAGE.BUILD and prove them in VERIFY.
Durations such as TIMEOUT need a unit ("600s", not "600").
