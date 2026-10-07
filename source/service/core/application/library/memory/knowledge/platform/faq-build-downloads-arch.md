---
key: rule/faq-build-downloads-arch
scope: PLATFORM
kind: RULE
nature: STATIC
audience: [naokifile]
tags: [download, arch, binary, node, curl, apt, 404]
evidence: [matrix-laravel, matrix-cli-tool]
---
# Prefer apt/vendor repos over hand-built release URLs; if you download binaries, map `uname -m` and verify the URL

Failures seen in IMAGE.BUILD: `curl: (22) The requested URL returned error: 404` followed by `gzip: stdin: unexpected end of file / tar: Child returned status 1` when downloading a Node tarball by a guessed version/arch name. A 404 piped to tar always looks like a gzip error: read the first line.

Rules:
- Install runtimes with the distro's package manager or the vendor's apt setup script (what finally worked for Node on Ubuntu: `curl -fsSL https://deb.nodesource.com/setup_22.x | bash - && apt-get install -y nodejs`; for PHP the ondrej PPA).
- If you must download a release asset, never hard-code the architecture. `uname -m` returns x86_64 / aarch64, while vendors name assets x64, amd64, arm64 or keep x86_64/aarch64 (ttyd keeps them, Node uses x64/arm64). Map explicitly and test the URL first with `curl -fsSI <url>` as its own step so a 404 fails with a clear message.
- Do not pipe a download straight into tar/bash without `-f` on curl: `curl -fsSL` makes HTTP errors fatal.
- Prove the tool in VERIFY (`node -v`, `ttyd --version`).
