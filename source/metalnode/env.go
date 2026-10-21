package main

import (
	"maps"

	"naokiagents/services/ecosystem"
)

// cloneEnvMap copies boot-time env for one VM. Nil/empty → nil (no alloc).
// This copy is omitted from status and durable state. Boot also writes a
// restricted runtime.env into the per-VM guest disk; export excludes that file.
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
