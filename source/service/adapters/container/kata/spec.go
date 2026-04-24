package kata

import (
	"slices"

	"github.com/containerd/containerd/v2/pkg/oci"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"naokiagents/service/core/ports/output"
)

func specOpts(cfg output.ContainerConfig, img oci.Image, platform string) []oci.SpecOpts {
	opts := []oci.SpecOpts{
		oci.WithDefaultSpecForPlatform(platform),
		oci.WithImageConfig(img),
	}
	if len(cfg.Env) > 0 {
		opts = append(opts, oci.WithEnv(envToSlice(cfg.Env)))
	}
	if cfg.WorkingDir != "" {
		opts = append(opts, oci.WithProcessCwd(cfg.WorkingDir))
	}
	if len(cfg.Command) > 0 {
		opts = append(opts, oci.WithProcessArgs(cfg.Command...))
	}
	opts = append(opts, mountOpts(cfg.Mounts)...)
	opts = append(opts, resourceOpts(cfg.Resources)...)
	opts = append(opts, networkOpts(cfg.NetworkMode, cfg.Ports)...)
	return opts
}

func envToSlice(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(m))
	for _, k := range keys {
		out = append(out, k+"="+m[k])
	}
	return out
}

func mountOpts(mounts []output.Mount) []oci.SpecOpts {
	if len(mounts) == 0 {
		return nil
	}
	specsMounts := make([]specs.Mount, 0, len(mounts))
	for _, m := range mounts {
		mo := []string{"rbind"}
		if m.ReadOnly {
			mo = append(mo, "ro")
		} else {
			mo = append(mo, "rw")
		}
		specsMounts = append(specsMounts, specs.Mount{
			Source:      m.HostPath,
			Destination: m.ContainerPath,
			Type:        "bind",
			Options:     mo,
		})
	}
	return []oci.SpecOpts{oci.WithMounts(specsMounts)}
}

func resourceOpts(r output.ResourceLimits) []oci.SpecOpts {
	var opts []oci.SpecOpts
	if r.MemoryBytes > 0 {
		opts = append(opts, oci.WithMemoryLimit(r.MemoryBytes))
	}
	if r.CPUCores > 0 {
		const period = uint64(100000)
		quota := int64(r.CPUCores * float64(period))
		opts = append(opts, oci.WithCPUCFS(quota, period))
	}
	return opts
}
