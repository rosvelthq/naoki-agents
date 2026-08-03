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
	// HostExpr holds the left-hand side verbatim when it is a generative token
	// (e.g. "${nki.service.web.port}") instead of a literal host port. It is the
	// declaration point for the service's identity and external exposure; the
	// application layer parses the nki reference out of it. Empty for plain ports.
	HostExpr string
}

// ParsePortSpec parses "8080", "8080:8080", "3001/tcp", or the generative form
// "${nki.service.web.port}:8080" (left side kept verbatim in HostExpr).
func ParsePortSpec(raw string) (PortSpec, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return PortSpec{}, fmt.Errorf("empty port spec")
	}
	proto := "tcp"
	if i := strings.LastIndexByte(s, '/'); i >= 0 && !strings.Contains(s[i:], "}") {
		proto = strings.ToLower(strings.TrimSpace(s[i+1:]))
		s = strings.TrimSpace(s[:i])
		if proto != "tcp" && proto != "udp" {
			return PortSpec{}, fmt.Errorf("unsupported protocol %q", proto)
		}
	}

	hostPart, containerPart, err := splitPortMapping(s)
	if err != nil {
		return PortSpec{}, fmt.Errorf("%w in %q", err, raw)
	}

	containerPort, err := parsePortNumber(containerPart)
	if err != nil {
		return PortSpec{}, fmt.Errorf("invalid container port in %q: %w", raw, err)
	}

	spec := PortSpec{ContainerPort: containerPort, Protocol: proto}
	switch {
	case hostPart == "":
		// container-only: "8080"
	case isInterpToken(hostPart):
		// generative host handle: "${nki.service.web.port}:8080" — kept verbatim.
		spec.HostExpr = hostPart
	default:
		hostPort, err := parsePortNumber(hostPart)
		if err != nil {
			return PortSpec{}, fmt.Errorf("invalid host port in %q: %w", raw, err)
		}
		spec.HostPort = hostPort
	}
	return spec, nil
}

// isInterpToken reports whether s is a "${...}" / "$..." interpolation token
// rather than a literal port number.
func isInterpToken(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), "$")
}

// splitPortMapping splits "HOST:CONTAINER" on the mapping colon, where HOST may be
// a "${...}" token that itself contains a ":-default" colon. Returns ("", s, nil)
// for a bare container port.
func splitPortMapping(s string) (host, container string, err error) {
	if strings.HasPrefix(s, "${") {
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return "", "", fmt.Errorf("unterminated ${...} token")
		}
		rest := strings.TrimSpace(s[end+1:])
		host = strings.TrimSpace(s[:end+1])
		if rest == "" {
			return "", "", fmt.Errorf("generative host port needs a :container mapping")
		}
		if !strings.HasPrefix(rest, ":") {
			return "", "", fmt.Errorf("invalid port mapping")
		}
		return host, strings.TrimSpace(rest[1:]), nil
	}
	switch parts := strings.Split(s, ":"); len(parts) {
	case 1:
		return "", parts[0], nil
	case 2:
		return parts[0], parts[1], nil
	default:
		return "", "", fmt.Errorf("invalid port mapping")
	}
}

// ParsePortSpecs parses and validates a list of IMAGE.PORTS strings.
//
// Several generative faces may share one container listen port
// (${nki.service.a.port}:8080 and ${nki.service.b.port}:8080) — domain aliases
// for Host-based apps. Plain / literal publish entries still require a unique
// container port (and must not collide with a generative face on the same port).
func ParsePortSpecs(raw []string) ([]PortSpec, error) {
	if len(raw) == 0 {
		return []PortSpec{{ContainerPort: defaultContainerPort, Protocol: "tcp"}}, nil
	}
	out := make([]PortSpec, 0, len(raw))
	// First claim per container port; generative multi-face may add more rows.
	seen := make(map[uint16]PortSpec, len(raw))
	for _, item := range raw {
		spec, err := ParsePortSpec(item)
		if err != nil {
			return nil, fmt.Errorf("IMAGE.PORTS: %w", err)
		}
		if prev, dup := seen[spec.ContainerPort]; dup {
			if prev.HostExpr == "" || spec.HostExpr == "" {
				return nil, fmt.Errorf("IMAGE.PORTS: duplicate container port %d", spec.ContainerPort)
			}
			// Both generative: same listen port, distinct faces — allowed.
		} else {
			seen[spec.ContainerPort] = spec
		}
		out = append(out, spec)
	}
	return out, nil
}

// UniquePublishPorts returns one PortSpec per containerPort+protocol for Docker /
// compose / provider publish. Generative multi-face rows that share a listen port
// collapse to a single binding.
func UniquePublishPorts(specs []PortSpec) []PortSpec {
	if len(specs) <= 1 {
		return specs
	}
	type key struct {
		port  uint16
		proto string
	}
	seen := make(map[key]struct{}, len(specs))
	out := make([]PortSpec, 0, len(specs))
	for _, s := range specs {
		proto := s.Protocol
		if proto == "" {
			proto = "tcp"
		}
		k := key{port: s.ContainerPort, proto: proto}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, s)
	}
	return out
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
