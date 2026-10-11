package library

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	"naokiagents/service/core/ports/output"
)

const commitMessage = "chore(naoki): promote NAOKIFILE revision"

// scratchDir returns an empty directory to clone into.
//
// It must not be the workspace mount. Promote boots the repository's own image
// and mounts an ephemeral volume at WorkspacePath — and an anonymous Docker
// volume is pre-populated with whatever the image already has at that path. For
// any repository whose NAOKIFILE builds into /workspace, the volume comes up
// holding the built tree, and `git clone` refuses a non-empty destination with
// "destination path already exists and is not an empty directory".
//
// A fresh mktemp directory sidesteps the mount topology entirely: promote only
// needs a checkout to write one file and push.
func scratchDir(ctx context.Context, env output.Environment) (string, error) {
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", "mktemp -d"}, "/")
	if err != nil {
		return "", fmt.Errorf("create promote checkout dir: %w", err)
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("create promote checkout dir exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	dir := strings.TrimSpace(res.Stdout)
	if dir == "" {
		return "", fmt.Errorf("create promote checkout dir: empty path")
	}
	return dir, nil
}

// PublishInput carries git/VCS context for one promotion attempt.
type PublishInput struct {
	JobID       string
	Owner       string
	Repo        string
	BaseBranch  string
	HeadBranch  string
	CloneURL    string
	ImageDigest string
	Content     []byte
}

// Publish writes .naoki/NAOKIFILE on headBranch and returns the commit SHA.
func Publish(ctx context.Context, envProvider output.EnvironmentsProvider, in PublishInput) (string, error) {
	if envProvider == nil {
		return "", fmt.Errorf("environments provider is not configured")
	}
	if strings.TrimSpace(in.ImageDigest) == "" {
		return "", fmt.Errorf("repository image is not available")
	}
	group := envProvider.NewGroup()
	defer func() { _ = group.Disconnect() }()

	repoKey := in.Owner + "/" + in.Repo
	cfg := output.EnvironmentConfig{
		Image: in.ImageDigest,
		Mounts: []output.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir:  agentlooptools.WorkspacePath,
		NetworkMode: output.NetworkBridge,
		JobID:       in.JobID,
		Labels: map[string]string{
			"naoki.job_id":   in.JobID,
			"naoki.repo_key": repoKey,
			"naoki.phase":    "naokifile-promote",
		},
	}
	wsEnv, err := group.Boot(ctx, "promote", cfg)
	if err != nil {
		return "", fmt.Errorf("boot promote environment: %w", err)
	}
	checkout, err := scratchDir(ctx, wsEnv)
	if err != nil {
		return "", err
	}
	if err := execlib.BootstrapWorkspace(ctx, wsEnv, repoKey, in.BaseBranch, in.CloneURL, in.HeadBranch, checkout); err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(in.Content)
	writeRes, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf("mkdir -p .naoki && echo %s | base64 -d > .naoki/NAOKIFILE", encoded)},
		checkout,
	)
	if err != nil {
		return "", fmt.Errorf("write naokifile: %w", err)
	}
	if writeRes.ExitCode != 0 {
		return "", fmt.Errorf("write naokifile exit %d: %s", writeRes.ExitCode, writeRes.Stderr)
	}
	addRes, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", checkout, "add", ".naoki/NAOKIFILE"},
		checkout,
	)
	if err != nil {
		return "", err
	}
	if addRes.ExitCode != 0 {
		return "", fmt.Errorf("git add exit %d: %s", addRes.ExitCode, addRes.Stderr)
	}
	commitRes, err := wsEnv.Exec(ctx, []string{
		"git", "-C", checkout,
		"-c", "user.name=naoki[bot]",
		"-c", "user.email=naoki-bot@example.com",
		"commit", "-m", commitMessage,
	}, checkout)
	if err != nil {
		return "", err
	}
	if commitRes.ExitCode != 0 {
		return "", fmt.Errorf("git commit exit %d: %s", commitRes.ExitCode, commitRes.Stderr)
	}
	headRes, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", checkout, "rev-parse", "HEAD"},
		checkout,
	)
	if err != nil {
		return "", err
	}
	if headRes.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse exit %d: %s", headRes.ExitCode, headRes.Stderr)
	}
	if err := execlib.MaterializeRemoteBranch(ctx, wsEnv, repoKey, in.HeadBranch, checkout); err != nil {
		return "", err
	}
	return strings.TrimSpace(headRes.Stdout), nil
}
