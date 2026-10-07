---
key: faq/faq-placeholders-fail
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [naokifile]
tags: [placeholder, run, smoke, validation]
evidence: [matrix-next-naokifile, matrix-express-pg]
---
# No placeholder commands: RUN must start the real app and SETUP must really prepare it

Smoke executes SETUP and RUN for real. Commands that only pretend (`sleep infinity`, `tail -f /dev/null`, `echo ready`, `false`, a hard-coded "TODO") either exit (RUN died before listening) or keep the VM alive without a listener (no port), and both fail the check. One diagnostic attempt in the run logs used `false` as a probe to print the environment: it fails smoke, so diagnose with `env`/`ls` in a SETUP step followed by the real command, never leave the probe in.
Fill every field from evidence in the repo: the actual start command (package.json scripts, Procfile, Makefile, README, Dockerfile CMD), the actual install/build steps, the base image matching the version files. If something is genuinely unknown, choose the most likely documented path and say which evidence you used; do not invent a command you could not justify.
A RUN that must fan out several processes (virtual display + VNC + web proxy) is one RUN line that starts helpers in the background and `exec`s the one that owns $PORT last.
