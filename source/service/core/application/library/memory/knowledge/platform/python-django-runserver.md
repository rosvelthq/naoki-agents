---
key: recipe/python-django-runserver
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [python, django, pip, runserver, sqlite]
evidence: [matrix-django]
---
# Django: pip install, migrate, loaddata, runserver 0.0.0.0:$PORT on python-slim

Applies with manage.py and requirements.txt (or pyproject). Working shape on python:3.12-slim:
```
IMAGE:
  BASE: "python:3.12-slim"
  PORTS: ["8000"]
  BUILD:
    - RUN: "apt-get update && apt-get install -y --no-install-recommends curl && rm -rf /var/lib/apt/lists/*"
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "pip install -r requirements.txt"
      - RUN: "python manage.py migrate"
      - RUN: "python manage.py loaddata <fixture>"     # only if the repo ships a fixture/seed
    RUN:
      - RUN: "python manage.py runserver 0.0.0.0:$PORT"
```
runserver binds 127.0.0.1:8000 by default, so `0.0.0.0:$PORT` is the binding fix. Find the fixture name in the repo (fixtures/ dirs, README) instead of guessing; skip loaddata if none exists.
python-slim has no curl: see the slim-images note (the platform uses it to fetch the repo).
If the repo needs system libs (psycopg2 -> libpq-dev, Pillow -> libjpeg-dev), add them in BUILD after the first failing pip step names them.
Django also validates the Host header (ALLOWED_HOSTS): see the host-protection catalog note.
