package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"time"

	"naokiagents/services/ecosystem"
)

// cloneEnvMap copies boot-time env for one VM. Nil/empty → nil (no alloc).
// This copy is omitted from status and durable state. Boot delivers it over
// vsock to guest tmpfs; new disks and retained builds never receive the values.
// After node restart, new-layout guests supply their tmpfs copy to exec/PTY.
func cloneEnvMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	return maps.Clone(in)
}

// attachBootEnv stamps the VM's boot-time env onto a pod exec request.
func attachBootEnv(req ecosystem.WireExecRequest, bootEnv map[string]string) ecosystem.WirePodExecRequest {
	return ecosystem.WirePodExecRequest{
		Argv:           req.Argv,
		WorkDir:        req.WorkDir,
		TimeoutSeconds: req.TimeoutSeconds,
		Env:            cloneEnvMap(bootEnv),
	}
}

// Only newly booted VMs pass here; adoption leaves existing guests untouched.
func waitNkpodWithBootEnv(ctx context.Context, v *vm, env map[string]string) error {
	if err := waitNkpod(ctx, v); err != nil {
		return err
	}
	return putBootEnv(ctx, v, env)
}

func putBootEnv(ctx context.Context, v *vm, env map[string]string) error {
	defer startPhase(ctx, "boot-spec")()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if env == nil {
		env = map[string]string{}
	}
	var payload any = env
	endpoint := "/boot-env"
	if v.diskBackend == guestDisksBackend {
		endpoint = "/boot-spec"
		payload = ecosystem.BootSpec{Env: env, OCI: v.ociSpec}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+v.controlHost(nkpodPort)+endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := v.controlClient()
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("nkpod boot environment delivery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("nkpod /boot-env HTTP 404: guest agent is too old; check for a stale template or disk-helper image/pin mismatch (rebuild the helper with matching nkpod and launcher, then update its SHA256 pin)")
	}
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		// A guest response may echo secrets. Report only the status.
		return fmt.Errorf("nkpod boot environment delivery HTTP %d", resp.StatusCode)
	}
	return nil
}
