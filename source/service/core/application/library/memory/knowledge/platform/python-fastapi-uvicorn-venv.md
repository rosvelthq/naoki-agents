---
key: recipe/python-fastapi-uvicorn-venv
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [python, fastapi, uvicorn, venv, pip]
evidence: [matrix-fastapi-compose]
---
# FastAPI: install into a .venv and run uvicorn --host 0.0.0.0 --port $PORT

Applies with a FastAPI/Starlette app (app/main.py, requirements.txt). uvicorn's default host is 127.0.0.1, so pass flags.

Working steps (python:3.12-slim, PORTS ["8000"]):
```
SETUP:
  - RUN: "python3 -m venv .venv"
  - RUN: ".venv/bin/pip install -r requirements.txt"
RUN:
  - RUN: ".venv/bin/uvicorn app.main:app --host 0.0.0.0 --port $PORT"
```
The module path (`app.main:app`) comes from the repo: grep for `FastAPI(`, the Dockerfile CMD or the README. A venv avoids "externally managed environment" pip errors on Debian/Ubuntu system Python and keeps SETUP and RUN consistent via explicit .venv/bin paths.
If a compose file lists a database service, see the notes on Postgres without compose and on docker-compose projects.
Verify: smoke shows port 8000 listening on all interfaces; GET /docs (FastAPI's Swagger UI) is a cheap check.
