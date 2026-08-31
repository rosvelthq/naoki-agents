# Linux pod spike image for boot-path smoke (git + TLS). Scope today: Linux workloads only.
# pod-runtime v2 requires systemd in the OCI rootfs.
FROM debian:bookworm-slim
RUN apt-get update \
  && apt-get install -y --no-install-recommends \
    systemd systemd-sysv \
    git curl ca-certificates netcat-openbsd \
  && rm -rf /var/lib/apt/lists/* \
  && ln -sf /lib/systemd/systemd /sbin/init
WORKDIR /workspace
