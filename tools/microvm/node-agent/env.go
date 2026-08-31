package main

import "maps"

// cloneEnvMap copies boot-time env for one VM. Nil/empty → nil (no alloc).
// Secrets stay in process memory only — never written to rootfs templates,
// status JSON, or host disk under the VM dir.
func cloneEnvMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	return maps.Clone(in)
}

// attachBootEnv stamps the VM's boot-time env onto an exec request.
// Client-supplied Env on the HTTP body is ignored (only the boot snapshot applies).
func attachBootEnv(req execReq, bootEnv map[string]string) execReq {
	req.Env = cloneEnvMap(bootEnv)
	return req
}
