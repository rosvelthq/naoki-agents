package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
	"naokiagents/services/ecosystem"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u == nil || u.provisioner == nil {
		return Response{}, fmt.Errorf("bootstrap: nil environments provisioner")
	}
	mount := wshelpers.EffectiveWorkspaceMount(cmd.WorkspaceMount)

	img := strings.TrimSpace(cmd.Image)
	if img == "" {
		return Response{}, fmt.Errorf("bootstrap: image is required")
	}

	env := wshelpers.MergeGitTerminalPrompt(cmd.Env)
	labels := make(map[string]string, len(cmd.Labels))
	for k, v := range cmd.Labels {
		labels[k] = v
	}

	wsMount, err := u.resolveMount(cmd, mount)
	if err != nil {
		return Response{}, err
	}

	spec, err := specFor(cmd, mount, wsMount, img, env, labels, u.provisioner.Declaration())
	if err != nil {
		return Response{}, err
	}

	got, err := u.provisioner.Provision(ctx, spec)
	if err != nil {
		if !wsMount.Ephemeral && strings.Contains(strings.ToLower(err.Error()), "bind source path does not exist") {
			return Response{}, fmt.Errorf("%w (host mount source was %s — "+
				"on Docker Desktop ensure Settings → Resources → File sharing covers this subtree; "+
				"avoid iCloud-/network-backed directories for bind mounts)", err, wsMount.HostPath)
		}
		// Provision is all-or-nothing, but a ref may come back on a failure the
		// caller could not observe, and then it is the only handle to what may
		// still be running. The contract says to check it on every error.
		if got.Ref != "" {
			_ = u.provisioner.Destroy(ctx, got.Ref)
		}
		return Response{}, err
	}
	booted, ok := got.Unit(workspaceUnitName)
	if !ok {
		_ = u.provisioner.Destroy(ctx, got.Ref)
		return Response{}, fmt.Errorf("bootstrap: provisioned ecosystem %q has no unit %q", got.Ref, workspaceUnitName)
	}

	return Response{Session: &Session{
		provisioner:    u.provisioner,
		ref:            got.Ref,
		unit:           booted,
		execWorkingDir: mount,
		stopGrace:      stopTimeoutDefault(cmd.StopTimeout),
	}}, nil
}

// workspaceUnitName is the single unit this use case provisions. It was the
// Boot key before, and it is Unit.Name now: same string, same meaning.
const workspaceUnitName = "workspace"

// specFor builds the spec, asking only for what decl says the driver honours.
//
// Three fields need that treatment, and each one is a silent drop that this
// migration turns into a decision written down:
//
//	Command. The keep-alive shell exists because a container with no foreground
//	process exits the instant it starts, and the workspace has to outlive the
//	boot. A unit that boots its own init — a microVM does — needs nothing of the
//	kind, and the remote protocol carries the field and reads it nowhere. So it
//	is asked for exactly when the driver says it honours it, which is the same
//	condition. Behaviour is unchanged on both substrates.
//
//	Labels. They are what the reaper finds orphans by. A driver with nowhere to
//	put them also has no label-based listing, so on such a driver they were
//	always dead weight. Unchanged too, and now visible.
//
//	CPU. A driver whose number is a count of whole CPUs cannot serve a fraction.
//	It used to truncate: 1.5 became 1, and nobody was told. Here it rounds UP to
//	the next whole CPU, which is a deliberate change — the workload gets at least
//	what its NAOKIFILE asked for instead of quietly less. It costs capacity on a
//	microVM node and it is the only behaviour change in this function.
func specFor(
	cmd Command,
	mount string,
	wsMount ecosystem.Mount,
	img string,
	env map[string]string,
	labels map[string]string,
	decl ecosystem.Declaration,
) (ecosystem.Spec, error) {
	limits := cmd.ResourceLimits
	if limits.CPUMillis%1000 != 0 && !decl.Supports(ecosystem.CapFractionalCPU) {
		limits.CPUMillis = ((limits.CPUMillis / 1000) + 1) * 1000
	}

	u := ecosystem.Unit{
		Name:       workspaceUnitName,
		Image:      img,
		Env:        env,
		Mounts:     []ecosystem.Mount{wsMount},
		Limits:     limits,
		Net:        cmd.NetworkMode,
		WorkingDir: mount,
	}
	if decl.Supports(ecosystem.CapBootCommand) {
		u.Command = keepAliveShellCmd()
	} else {
		// WorkingDir travels with Command under one capability, so a driver that
		// honours neither must not be asked for either.
		u.WorkingDir = ""
	}

	spec := ecosystem.Spec{
		Name:  strings.TrimSpace(cmd.JobID),
		Units: []ecosystem.Unit{u},
	}
	if len(labels) > 0 && decl.Supports(ecosystem.CapLabels) {
		spec.Labels = labels
	}
	return spec, nil
}

// resolveMount builds the workspace Mount for cfg. An empty
// HostWorkspaceHostPath produces an ephemeral (environment-managed) mount;
// a non-empty path produces a host bind mount after basic validation.
func (u *UseCase) resolveMount(cmd Command, mountPath string) (ecosystem.Mount, error) {
	hostRaw := filepath.Clean(strings.TrimSpace(cmd.HostWorkspaceHostPath))
	if hostRaw == "" || hostRaw == "." {
		return ecosystem.Mount{
			Path:      mountPath,
			ReadOnly:  cmd.ReadOnly,
			Ephemeral: true,
		}, nil
	}

	hostAbs, err := filepath.Abs(hostRaw)
	if err != nil {
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: abs workspace %q: %w", hostRaw, err)
	}
	fi, err := os.Stat(hostAbs)
	if err != nil {
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: stat workspace %q: %w", hostAbs, err)
	}
	if !fi.IsDir() {
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: host workspace %q is not a directory", hostAbs)
	}

	probe, probeErr := os.CreateTemp(hostAbs, ".naoki-mount-probe-*")
	if probeErr != nil {
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: workspace sync probe create: %w", probeErr)
	}
	if probeErr = probe.Sync(); probeErr != nil {
		n := probe.Name()
		_ = probe.Close()
		_ = os.Remove(n)
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: workspace fsync: %w", probeErr)
	}
	probeName := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(probeName)
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: close sync probe: %w", err)
	}
	if err := os.Remove(probeName); err != nil {
		return ecosystem.Mount{}, fmt.Errorf("bootstrap: remove sync probe: %w", err)
	}

	return ecosystem.Mount{
		HostPath: hostAbs,
		Path:     mountPath,
		ReadOnly: cmd.ReadOnly,
	}, nil
}

func keepAliveShellCmd() []string {
	return []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
}

func stopTimeoutDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return 5 * time.Second
	}
	return d
}
