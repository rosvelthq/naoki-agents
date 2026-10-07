---
key: recipe/static-site-http-server
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [static, html, python, http-server, alpine]
evidence: [matrix-static-site]
---
# Static site without a build: serve it with `python3 -m http.server --bind 0.0.0.0 $PORT`

Applies when the repo is plain HTML/CSS/JS (index.html at the root, no package.json build). A tiny image is enough:
```
IMAGE:
  BASE: "python:3.12-alpine"
  PORTS: ["8080"]
  BUILD:
    - RUN: "apk add --no-cache curl"
VERIFY: [{RUN: "python3 --version && curl --version"}]
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "test -f index.html"        # cheap assertion that the docroot is right
    RUN:
      - RUN: "python3 -m http.server --bind 0.0.0.0 ${PORT:-8080}"
```
`http.server` serves the working directory; `--bind` must be 0.0.0.0 (its default already is all interfaces on recent Python, but being explicit also documents it). If the site lives in a subfolder (public/, docs/, dist/), start with `--directory <dir>` instead of changing WORKDIR.
If there is a build step (package.json with `build`), build in SETUP and serve the output dir the same way, instead of running a dev server.
Verify: GET / returns index.html.
