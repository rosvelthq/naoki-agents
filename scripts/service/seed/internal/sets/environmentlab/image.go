package environmentlab

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const environmentAlpineDockerfile = `FROM alpine:3.20
RUN apk add --no-cache bash git nodejs npm
WORKDIR /workspace/repo
CMD ["sh"]
`

const environmentBackendDockerfile = `FROM alpine:3.20
RUN apk add --no-cache bash git nodejs npm docker-cli
WORKDIR /workspace/repo
CMD ["sh"]
`

func buildEnvironmentLabImage(ctx context.Context, fingerprint, dockerfile string) (string, error) {
	dir, err := os.MkdirTemp("", "naoki-environmentlab-image-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		return "", err
	}

	registry := strings.TrimSpace(os.Getenv("INTERNAL__OCI__REGISTRY"))
	if registry == "" {
		registry = "127.0.0.1:11032"
	}
	prefix := strings.Trim(strings.TrimSpace(os.Getenv("INTERNAL__OCI__REPOSITORY_PREFIX")), "/")
	if prefix == "" {
		prefix = "naoki/dev"
	}
	localTag := "naoki-environmentlab:local"
	remoteTag := registry + "/" + prefix + "/naoki-build:" + strings.TrimPrefix(fingerprint, "sha256:")

	if out, err := runCmd(ctx, dir, "docker", "build", "-t", localTag, "."); err != nil {
		return "", fmt.Errorf("docker build: %w\n%s", err, out)
	}
	if out, err := runCmd(ctx, dir, "docker", "tag", localTag, remoteTag); err != nil {
		return "", fmt.Errorf("docker tag: %w\n%s", err, out)
	}
	if out, err := runCmd(ctx, dir, "docker", "push", remoteTag); err != nil {
		return "", fmt.Errorf("docker push: %w\n%s", err, out)
	}

	inspectOut, err := runCmd(ctx, dir, "docker", "inspect", remoteTag, "--format", "{{index .RepoDigests 0}}")
	if err != nil {
		return "", fmt.Errorf("docker inspect: %w\n%s", err, inspectOut)
	}
	digest := strings.TrimSpace(inspectOut)
	if digest == "" {
		return "", fmt.Errorf("empty digest after push")
	}
	return digest, nil
}

func runCmd(ctx context.Context, dir string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
