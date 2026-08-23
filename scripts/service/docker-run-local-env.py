#!/usr/bin/env python3
"""Load presentation .env via service-dotenv and run naoki-api in Docker.

Does not print secret values. Rewrites loopback hosts for container networking
and turns bare *.pem paths into file:/keys/<basename> (keys dir mounted).
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
DOTENV_DIR = REPO / "scripts" / "service" / "dotenv"
KEYS_DIR = REPO / "source" / "service" / "presentation" / "service" / "keys"
IMAGE = os.environ.get("NAOKI_API_IMAGE", "naoki-api:local")
NAME = os.environ.get("NAOKI_API_NAME", "naoki-api-local")
PORT = os.environ.get("NAOKI_API_PORT", "8080")


def load_env() -> dict[str, str]:
    dotenv_file = os.environ.get("NAOKI_DOTENV", "").strip()
    cmd = ["go", "run", "."]
    if dotenv_file:
        cmd.extend(["--file", dotenv_file])
    cmd.append("json")
    out = subprocess.check_output(
        cmd,
        cwd=DOTENV_DIR,
        stderr=subprocess.PIPE,
    )
    data = json.loads(out.decode())
    if not isinstance(data, dict):
        raise SystemExit("service-dotenv json: expected object")
    return {str(k): str(v) for k, v in data.items()}


def rewrite_host(value: str) -> str:
    # Container cannot reach host loopback; Supabase/local ports are on the host.
    for old in ("127.0.0.1", "localhost"):
        value = value.replace(old, "host.docker.internal")
    return value


def rewrite_pem_path(value: str) -> str:
    v = value.strip()
    if not v or v.startswith("file:") or v.startswith("-----"):
        return value
    # bare path to a pem (relative or absolute under keys/)
    name = Path(v).name
    if name.endswith(".pem") and (KEYS_DIR / name).is_file():
        return f"file:/keys/{name}"
    return value


def main() -> int:
    env = load_env()
    transformed: dict[str, str] = {}
    for k, v in env.items():
        v = rewrite_host(v)
        v = rewrite_pem_path(v)
        transformed[k] = v

    # Distroless runs as nonroot and cannot use the mounted docker.sock.
    # Empty provider keeps bootstrap viable for API/PEM smoke tests.
    if os.environ.get("NAOKI_KEEP_DOCKER_PROVIDER") != "1":
        if transformed.get("INTERNAL__ENVIRONMENT__PROVIDER", "").strip():
            print(
                "note: overriding INTERNAL__ENVIRONMENT__PROVIDER → empty "
                "(set NAOKI_KEEP_DOCKER_PROVIDER=1 to keep .env value)",
                file=sys.stderr,
            )
            transformed["INTERNAL__ENVIRONMENT__PROVIDER"] = ""

    # Write KEY=value for docker --env-file. Multiline values are unsupported by
    # Docker's env-file parser, so those go via the process environment + -e KEY.
    flat: dict[str, str] = {}
    multiline: dict[str, str] = {}
    for k, v in transformed.items():
        if "\n" in v or "\r" in v:
            multiline[k] = v
        else:
            flat[k] = v

    fd, path = tempfile.mkstemp(prefix="naoki-docker-env-", suffix=".env")
    os.close(fd)
    env_path = Path(path)
    try:
        lines = [f"{k}={v}" for k, v in sorted(flat.items())]
        env_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
        os.chmod(env_path, 0o600)

        run_env = os.environ.copy()
        run_env.update(multiline)

        cmd = [
            "docker",
            "run",
            "--rm",
            "--name",
            NAME,
            "-p",
            f"{PORT}:8080",
            "--add-host=host.docker.internal:host-gateway",
            "--env-file",
            str(env_path),
            "-v",
            f"{KEYS_DIR}:/keys:ro",
        ]
        # Honor INTERNAL__ENVIRONMENT__PROVIDER=docker from .env.
        if transformed.get("INTERNAL__ENVIRONMENT__PROVIDER", "").strip().lower() == "docker":
            cmd.extend(["-v", "/var/run/docker.sock:/var/run/docker.sock"])
        for k in sorted(multiline):
            cmd.extend(["-e", k])  # value taken from client env (multiline-safe)
        cmd.append(IMAGE)

        print(
            f"keys={len(transformed)} flat={len(flat)} multiline={len(multiline)} "
            f"image={IMAGE} name={NAME} port={PORT}",
            file=sys.stderr,
        )
        # Do not print cmd values / env contents.
        return subprocess.call(cmd, env=run_env)
    finally:
        try:
            env_path.unlink(missing_ok=True)
        except OSError:
            pass


if __name__ == "__main__":
    raise SystemExit(main())
