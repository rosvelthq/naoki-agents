---
key: rule/slim-images-need-curl
scope: PLATFORM
kind: RULE
nature: STATIC
audience: [naokifile]
tags: [curl, slim, alpine, debian, node, python, rust, base-image]
evidence: [matrix-next-plain, matrix-django, matrix-cli-tool, matrix-static-site]
---
# Slim/minimal base images lack curl and wget: install curl in IMAGE.BUILD, the smoke fetches the repo with it

The platform downloads the repository archive inside the image with curl (or wget). Images like node:*-slim, python:*-slim, rust:*-slim and many alpine/debian minimal variants ship neither, which fails the smoke at once with: `fetch repo archive: fetch archive exit 127: need curl or wget` (classified as a build failure). It was the first failure on Next, Django and the Rust CLI repos.

Always include it, plus ca-certificates for HTTPS, and probe it in VERIFY:
```
# Debian/Ubuntu based
- RUN: "apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*"
# Alpine
- RUN: "apk add --no-cache curl"
VERIFY:
  - RUN: "curl --version"
```
Fixing it by switching to the non-slim tag also works (node:22-bookworm had it), at the price of a bigger image.
A NAOKIFILE committed in the repo with a slim base and no curl cannot pass smoke; propose the same one-line BUILD addition rather than another base.
Another failure of the same family: `exit 22 ... 404` while fetching the archive means the ref/commit is not available yet (e.g. not pushed), not a missing tool.
