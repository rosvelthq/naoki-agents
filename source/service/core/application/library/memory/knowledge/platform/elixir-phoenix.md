---
key: recipe/elixir-phoenix
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [elixir, phoenix, mix, hex]
evidence: [matrix-phoenix]
---
# Phoenix: hex/rebar + build tools in the image, `mix setup`, `mix phx.server` on 4000

Applies with mix.exs and a :phoenix dependency. Working (elixir:1.18-slim, PORTS ["4000"]):
```
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git build-essential inotify-tools && rm -rf /var/lib/apt/lists/*"
  - RUN: "mix local.hex --force"
  - RUN: "mix local.rebar --force"
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "mix local.hex --force && mix local.rebar --force"    # repeat: build-time HOME may differ from runtime HOME
      - RUN: "mix setup"       # the repo's alias: deps.get, ecto.setup, assets
    RUN:
      - RUN: "mix phx.server"
```
git is required because deps may be git sources; build-essential for NIFs; inotify-tools silences the code reloader.
Binding: in this repo config/dev.exs already had `http: [ip: {0, 0, 0, 0}]` (the Phoenix generator's docker-friendly default) and config/runtime.exs read `PORT` (default 4000); check both files, as older apps bind {127,0,0,1}. No flag exists for it: if dev.exs binds loopback, the fix is the config (or an env var the app reads), so read the repo first.
Phoenix 1.8 projects here used SQLite (no DB server); verify the DB adapter in config/dev.exs before adding Postgres.
Verify: port 4000 listening on 0.0.0.0; first run compiles for a while.
