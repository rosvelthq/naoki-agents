---
key: recipe/ruby-rails-slim-image
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [ruby, rails, sqlite, bundler]
evidence: [matrix-rails]
---
# Rails app on ruby:*-slim: native-gem packages, db:prepare + db:seed, bind -b 0.0.0.0

Applies when there is a Gemfile with rails and bin/rails. Pick the BASE tag from .ruby-version / the Gemfile `ruby` line (here ruby:3.3.12-slim). The slim image has no compiler, so gems with native extensions fail to build unless the packages are installed.

Working NAOKIFILE parts:
```
BUILD:
  - RUN: "apt-get update -qq && apt-get install --no-install-recommends -y build-essential curl git libjemalloc2 libvips libyaml-dev pkg-config sqlite3 tzdata && rm -rf /var/lib/apt/lists/*"
VERIFY: [ruby --version, bundle --version, sqlite3 --version, curl --version]
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "bundle install"
      - RUN: "bin/rails db:prepare"
      - RUN: "bin/rails db:seed"
    RUN:
      - RUN: "bin/rails server -b 0.0.0.0 -p ${PORT:-3000}"
```
Hints in the repo: the Dockerfile's `apt-get install` list and DB in config/database.yml (sqlite3 needs no server). If the database is postgres/mysql, see the Postgres note; do not assume sqlite.
Rails' default dev port is 3000. Without `-b 0.0.0.0` Rails binds loopback only and smoke fails.
After it boots, requests may be answered 403 "Blocked hosts": see the Rails blocked-hosts note.
