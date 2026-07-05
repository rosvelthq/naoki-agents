package naokifile

import (
	"fmt"
	"strconv"
	"strings"
)

const defaultContainerPort = 8080

// PortSpec is a parsed IMAGE.PORTS entry (docker-compose style).
type PortSpec struct {
	ContainerPort uint16
	HostPort      uint16 // 0 = not published to host
	Protocol      string // tcp or udp
}

// ParsePortSpec parses "8080", "8080:8080", or "3001/tcp".
func ParsePortSpec(raw string) (PortSpec, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return PortSpec{}, fmt.Errorf("empty port spec")
	}
	proto := "tcp"
	if i := strings.IndexByte(s, '/'); i >= 0 {
		proto = strings.ToLower(strings.TrimSpace(s[i+1:]))
		s = strings.TrimSpace(s[:i])
		if proto != "tcp" && proto != "udp" {
			return PortSpec{}, fmt.Errorf("unsupported protocol %q", proto)
		}
	}

	var hostPart, containerPart string
	switch parts := strings.Split(s, ":"); len(parts) {
	case 1:
		containerPart = parts[0]
	case 2:
		hostPart, containerPart = parts[0], parts[1]
	default:
		return PortSpec{}, fmt.Errorf("invalid port mapping %q", raw)
	}

	containerPort, err := parsePortNumber(containerPart)
	if err != nil {
		return PortSpec{}, fmt.Errorf("invalid container port in %q: %w", raw, err)
	}
	var hostPort uint16
	if hostPart != "" {
		hostPort, err = parsePortNumber(hostPart)
		if err != nil {
			return PortSpec{}, fmt.Errorf("invalid host port in %q: %w", raw, err)
		}
	}

	return PortSpec{
		ContainerPort: containerPort,
		HostPort:      hostPort,
		Protocol:      proto,
	}, nil
}

// ParsePortSpecs parses and validates a list of IMAGE.PORTS strings.
func ParsePortSpecs(raw []string) ([]PortSpec, error) {
	if len(raw) == 0 {
		return []PortSpec{{ContainerPort: defaultContainerPort, Protocol: "tcp"}}, nil
	}
	out := make([]PortSpec, 0, len(raw))
	seen := make(map[uint16]struct{}, len(raw))
	for _, item := range raw {
		spec, err := ParsePortSpec(item)
		if err != nil {
			return nil, fmt.Errorf("IMAGE.PORTS: %w", err)
		}
		if _, dup := seen[spec.ContainerPort]; dup {
			return nil, fmt.Errorf("IMAGE.PORTS: duplicate container port %d", spec.ContainerPort)
		}
		seen[spec.ContainerPort] = struct{}{}
		out = append(out, spec)
	}
	return out, nil
}

// ResolvedPorts returns parsed ports or the default single 8080/tcp entry.
func (img Image) ResolvedPorts() ([]PortSpec, error) {
	return ParsePortSpecs(img.Ports)
}

// PrimaryPort returns the first declared container port (default 8080).
func (img Image) PrimaryPort() (uint16, error) {
	ports, err := img.ResolvedPorts()
	if err != nil {
		return 0, err
	}
	return ports[0].ContainerPort, nil
}

// PublishedHostPortForPrimary returns the host-side published port for the image's
// primary container port (e.g. "10001:3000" → 10001). Falls back to container port when unpublished.
func (img Image) PublishedHostPortForPrimary() (uint16, error) {
	ports, err := img.ResolvedPorts()
	if err != nil {
		return 0, err
	}
	spec := ports[0]
	if spec.HostPort != 0 {
		return spec.HostPort, nil
	}
	return spec.ContainerPort, nil
}

func parsePortNumber(s string) (uint16, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("port must be 1-65535")
	}
	return uint16(n), nil
}
