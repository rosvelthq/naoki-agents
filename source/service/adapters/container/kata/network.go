package kata

import (
	"encoding/json"
	"sort"

	"github.com/containerd/containerd/v2/pkg/oci"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"naokiagents/service/core/ports/output"
)

const annotationCNIPortMappings = "io.containerd.cni.portmap"

func networkOpts(mode output.NetworkMode, ports []output.PortMapping) []oci.SpecOpts {
	switch mode {
	case output.NetworkNone:
		return []oci.SpecOpts{
			oci.WithLinuxNamespace(specs.LinuxNamespace{Type: specs.NetworkNamespace}),
		}
	case output.NetworkHost:
		return []oci.SpecOpts{
			oci.WithHostNamespace(specs.NetworkNamespace),
		}
	case output.NetworkBridge:
		return bridgeSpecOpts(ports)
	default:
		return nil
	}
}

func bridgeSpecOpts(ports []output.PortMapping) []oci.SpecOpts {
	if len(ports) == 0 {
		return nil
	}
	cp := append([]output.PortMapping(nil), ports...)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].HostPort != cp[j].HostPort {
			return cp[i].HostPort < cp[j].HostPort
		}
		if cp[i].ContainerPort != cp[j].ContainerPort {
			return cp[i].ContainerPort < cp[j].ContainerPort
		}
		return cp[i].Protocol < cp[j].Protocol
	})
	b, err := json.Marshal(cp)
	if err != nil {
		return nil
	}
	return []oci.SpecOpts{
		oci.WithAnnotations(map[string]string{
			annotationCNIPortMappings: string(b),
		}),
	}
}
