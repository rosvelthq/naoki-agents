package bootsmoke_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	environmentmicrovm "naokiagents/service/adapters/environments/microvm"
	"naokiagents/service/core/ports/output"
)

func TestBridgeGroupSmokeMicroVM(t *testing.T) {
	if os.Getenv("NAOKI_MICROVM_BRIDGE_SMOKE") != "1" {
		t.Skip("set NAOKI_MICROVM_BRIDGE_SMOKE=1 to run multi-service bridge smoke")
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

	type bootResult struct {
		key string
		env output.Environment
		err error
	}
	results := make(chan bootResult, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"api", "web"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			env, err := group.Boot(context.Background(), key, output.EnvironmentConfig{
				Image:       image,
				NetworkMode: output.NetworkBridge,
				JobID:       projectID,
				Resources: output.ResourceLimits{
					CPUCores:    1,
					MemoryBytes: 512 * 1024 * 1024,
				},
			})
			results <- bootResult{key: key, env: env, err: err}
		}(key)
	}
	wg.Wait()
	close(results)

	envs := make(map[string]output.Environment, 2)
	for res := range results {
		if res.err != nil {
			t.Fatalf("boot %q: %v", res.key, res.err)
		}
		envs[res.key] = res.env
	}

	api := envs["api"]
	web := envs["web"]
	startCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	startAPI := `nohup /bin/sh -c 'while true; do printf "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\nbridge" | nc -l -p 8080; done' >/tmp/api.log 2>&1 &`
	if res, err := api.Exec(startCtx, []string{"/bin/sh", "-c", startAPI}, "/"); err != nil {
		t.Fatal(err)
	} else if res.ExitCode != 0 {
		t.Fatalf("start api listener exit %d: %s", res.ExitCode, res.Stderr)
	}

	probeCtx, cancelProbe := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelProbe()
	probe := `for i in $(seq 1 30); do curl -fsS http://api:8080/ && exit 0; sleep 1; done; exit 1`
	deadline := time.Now().Add(2 * time.Minute)
	var lastErr error
	for time.Now().Before(deadline) {
		res, err := web.Exec(probeCtx, []string{"/bin/sh", "-c", probe}, "/")
		if err == nil && res.ExitCode == 0 && res.Stdout == "bridge" {
			lastErr = nil
			break
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("exit=%d stdout=%q stderr=%q", res.ExitCode, res.Stdout, res.Stderr)
		}
		time.Sleep(time.Second)
	}
	if lastErr != nil {
		t.Fatalf("web -> api bridge DNS: %v", lastErr)
	}

	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	cleaned = true
}
