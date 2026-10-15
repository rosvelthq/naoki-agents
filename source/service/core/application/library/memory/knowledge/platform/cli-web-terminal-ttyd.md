---
key: recipe/cli-web-terminal-ttyd
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile, assistant]
tags: [cli, library, terminal, ttyd, rust, non-http, arch]
evidence: [matrix-cli-tool]
---
# CLI/library with no UI: expose a web terminal with ttyd on $PORT; fetch the binary for the node's CPU arch

Applies when the project is a command-line tool or library (no server, no window). The preview becomes a browser terminal in the repo, where the user can run the tool.
Does not apply to an empty repository (only README/LICENSE/config, no source): there is nothing to run yet, so do not add ttyd or any server just to have a preview; say the repo has no app to run. Every running service already has a built-in terminal in the preview toolbar; this recipe exists only to give a portless CLI something to show.
```
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*"
  - RUN: "curl -fsSL -o /usr/local/bin/ttyd https://github.com/tsl0922/ttyd/releases/download/1.7.7/ttyd.$(uname -m)"
  - RUN: "chmod +x /usr/local/bin/ttyd"
VERIFY: [{RUN: "ttyd --version"}]
WORKFLOWS:
  SCRIPTS:
    SETUP: [{RUN: "cargo build --release"}]      # whatever builds the tool
    RUN:   [{RUN: "ttyd -W -p $PORT bash"}]
```
Architecture: the node's CPU may be x86_64 or aarch64, and the binary must match it. ttyd's release assets are named `ttyd.x86_64` / `ttyd.aarch64`, which is exactly `uname -m`, so use `$(uname -m)` and never hard-code `x86_64`: a hard-coded arch breaks on the other CPU (wrong binary: "exec format error"). Other vendors name archs differently (x64/amd64/arm64): check the asset list before mapping.
`-W` makes the terminal writable. ttyd listens on all interfaces by default. Add the built tool's directory to PATH or print a hint (README usage) so the user can type the command.
Toolchain on PATH caveats for Rust: see the toolchain PATH note.
Verify: ttyd --version in VERIFY; smoke sees $PORT listening.
