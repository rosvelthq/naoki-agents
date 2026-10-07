---
key: recipe/postgres-without-compose
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [postgres, postgresql, database, apt, express, fastapi, node, python]
evidence: [matrix-express-pg, matrix-fastapi-compose]
---
# App needs Postgres and the environment has no compose: install postgresql in the image and start it in SETUP

Applies when the app reads DATABASE_URL / PG* settings or a README says "needs Postgres". Run Postgres inside the same image (apt) and start it before the steps that connect. Worked in two repos:
```
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends postgresql postgresql-contrib curl && rm -rf /var/lib/apt/lists/*"
WORKFLOWS:
  ENVIRONMENT:
    VARIABLES:
      DATABASE_URL: "postgres://postgres:postgres@localhost:5432/appdb"
  SCRIPTS:
    SETUP:
      - RUN: "service postgresql start"
      - RUN: "su - postgres -c \"createdb appdb || true\""
      - RUN: "su - postgres -c \"psql -c \\\"ALTER USER postgres WITH PASSWORD 'postgres';\\\"\""
      - RUN: "npm install && npm run db:setup"      # the repo's own schema/seed step
```
Pitfalls observed:
- ENVIRONMENT values are literal, not shell-expanded. `DATABASE_URL: "${DATABASE_URL:-postgres://...}"` reached the app as that literal text and `db:setup` failed. Write the final URL.
- Start the server first (`service postgresql start`) and make creation steps idempotent (`|| true`): SETUP can run more than once on the same image.
- If password auth gets in the way, a working variant rewrote /etc/postgresql/*/main/pg_hba.conf methods to `trust` before starting.
Take the db name, user and port from the repo (.env.example, compose file, config). Use the same url for RUN: it is in WORKFLOWS.ENVIRONMENT, shared by SETUP and RUN.
