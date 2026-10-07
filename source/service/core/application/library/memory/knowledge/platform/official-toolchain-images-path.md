---
key: recipe/official-toolchain-images-path
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [go, golang, rust, cargo, rustup, path, base-image, toolchain]
evidence: [matrix-go-api, matrix-cli-tool]
---
# golang:/rust: images: toolchain not on PATH in build steps (go/cargo 'not found'); set PATH and homes explicitly

Observed: with `golang:1.22-bookworm` VERIFY `go version` failed with "go: not found" (exit 127); with `rust:1.85-slim` VERIFY failed with "cargo: not found", and later "rustup could not choose a version of cargo ... no default is configured". The steps run with a minimal PATH and HOME=/, not the image's login environment.

Working Go (set PATH in IMAGE.ENVIRONMENT and a symlink):
```
IMAGE:
  ENVIRONMENT:
    VARIABLES:
      PATH: "/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
  BUILD:
    - RUN: "ln -sf /usr/local/go/bin/go /usr/bin/go"
WORKFLOWS: { SCRIPTS: { SETUP: [{RUN: "go build -o tasks-api ."}], RUN: [{RUN: "./tasks-api"}] } }
```
Working Rust: set CARGO_HOME=/usr/local/cargo, RUSTUP_HOME=/usr/local/rustup and PATH=/usr/local/cargo/bin:... in BOTH IMAGE.ENVIRONMENT and WORKFLOWS.ENVIRONMENT, and symlink them for HOME=/:
```
- RUN: "ln -sf /usr/local/rustup /root/.rustup && ln -sf /usr/local/cargo /root/.cargo"
- RUN: "ln -sf /usr/local/rustup /.rustup && ln -sf /usr/local/cargo /.cargo && ln -sf /usr/local/cargo/bin/* /usr/bin/"
SETUP: cargo build --release
```
Go server note: the Go sample read PORT from the environment (default 3001) and listened on ":PORT" (all interfaces), so only the PORTS entry had to match; look for os.Getenv("PORT") and the default port in main.go.
Same idea for any image whose toolchain lives outside the default PATH: run `which <tool>` in VERIFY.
