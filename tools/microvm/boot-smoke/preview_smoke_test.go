package bootsmoke_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	environmentmicrovm "naokiagents/service/adapters/environments/microvm"
	"naokiagents/service/core/ports/output"
)

func TestPreviewReachableMicroVM(t *testing.T) {
	if os.Getenv("NAOKI_MICROVM_PREVIEW_SMOKE") != "1" {
		t.Skip("set NAOKI_MICROVM_PREVIEW_SMOKE=1 to run preview reachability smoke")
	}
	nodeURL := previewNodeURL()
	image := previewBootImage()
	projectID := bootSmokeEnvironmentID(t)

	provider, err := environmentmicrovm.NewProvider(environmentmicrovm.Config{
		NodeURL:          nodeURL,
		PollInterval:     2 * time.Second,
		ProvisionTimeout: 10 * time.Minute,
		DeleteTimeout:    3 * time.Minute,
		TTLMinutes:       30,
	})
	if err != nil {
		t.Fatal(err)
	}
	group := provider.NewGroup()
	cleaned := false
	defer func() {
		if !cleaned {
			_ = group.Disconnect()
		}
	}()

	const containerPort = 3000
	env, err := group.Boot(context.Background(), "preview", output.EnvironmentConfig{
		Image:       image,
		NetworkMode: output.NetworkBridge,
		JobID:       projectID,
		Ports: []output.PortMapping{{
			EnvironmentPort: containerPort,
			Protocol:        "tcp",
		}},
		Resources: output.ResourceLimits{
			CPUCores:    1,
			MemoryBytes: 512 * 1024 * 1024,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	startCtx, cancelStart := context.WithTimeout(context.Background(), time.Minute)
	defer cancelStart()
	startScript := fmt.Sprintf(
		`nohup /bin/sh -c 'while true; do printf "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok" | nc -l -p %d; done' >/tmp/preview-http.log 2>&1 &`,
		containerPort,
	)
	if res, err := env.Exec(startCtx, []string{"/bin/sh", "-c", startScript}, "/"); err != nil {
		t.Fatal(err)
	} else if res.ExitCode != 0 {
		t.Fatalf("start preview listener exit %d: %s", res.ExitCode, res.Stderr)
	}

	addr, err := provider.ContainerReachableAddr(
		context.Background(),
		env.Name(),
		projectID,
		containerPort,
	)
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Minute)
	var lastErr error
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && string(body) == "ok" {
				lastErr = nil
				break
			}
			lastErr = fmt.Errorf("status=%d body=%q", resp.StatusCode, body)
		} else {
			lastErr = err
		}
		time.Sleep(time.Second)
	}
	if lastErr != nil {
		t.Fatalf("preview HTTP via %s: %v", addr, lastErr)
	}

	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	cleaned = true
}

func previewNodeURL() string {
	if v := os.Getenv("NAOKI_MICROVM_NODE_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:8090"
}

func previewBootImage() string {
	if v := os.Getenv("NAOKI_MICROVM_BOOT_IMAGE"); v != "" {
		return v
	}
	return "host.lima.internal:11032/naoki/dev/naoki-boot:spike"
}
