package main

import (
	"fmt"
	"strconv"
	"strings"

	"naokiagents/service/core/application/library/environments/phases"
)

// invocation is the context the user set before the keyword: -p names the
// runtime project, -t names one service inside it. Which of the two a command
// requires is the command's business; both are optional here.
type invocation struct {
	project string
	target  string
}

// parseGlobalFlags consumes -p/-t before the command keyword. They are global
// on purpose: `nkfile -t api exec RUN` reads as a context followed by an action,
// and it keeps every command from re-declaring the same two flags.
func parseGlobalFlags(args []string) (invocation, []string, error) {
	var inv invocation
	for len(args) > 0 {
		a := args[0]
		var target *string
		switch {
		case a == "-p" || a == "--project":
			target = &inv.project
		// -t has no long form on purpose: --target is the NKI tier, a different
		// thing that belongs after the keyword. See parseTierFlag.
		case a == "-t":
			target = &inv.target
		case strings.HasPrefix(a, "--project="):
			inv.project = strings.TrimPrefix(a, "--project=")
			args = args[1:]
			continue
		default:
			return inv, args, nil
		}
		if len(args) < 2 {
			return inv, nil, usageError{msg: fmt.Sprintf("%s needs a value", a)}
		}
		*target = strings.TrimSpace(args[1])
		args = args[2:]
	}
	return inv, args, nil
}

// proxySpec is --proxy as written. Port 0 means "pick a free one", which only
// becomes a number when someone is about to bind it.
type proxySpec struct {
	host string
	port int
}

// defaultProxyHost is the wildcard base the local group proxy answers on.
// *.localhost resolves to loopback without touching /etc/hosts on macOS and
// modern Linux, which is what makes per-service hostnames usable offline.
const defaultProxyHost = "service.localhost"

// parseProxyFlag reads the optional-argument --proxy flag. A bare --proxy takes
// the default host and a free port; --proxy <host[:port]> overrides either.
// The argument is optional, so a following flag ends the form.
func parseProxyFlag(args []string) (*proxySpec, []string, error) {
	var spec *proxySpec
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		raw := ""
		switch {
		case a == "--proxy":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				raw = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--proxy="):
			raw = strings.TrimPrefix(a, "--proxy=")
		default:
			rest = append(rest, a)
			continue
		}
		parsed, err := parseProxySpec(raw)
		if err != nil {
			return nil, nil, err
		}
		spec = parsed
	}
	return spec, rest, nil
}

func parseProxySpec(raw string) (*proxySpec, error) {
	spec := &proxySpec{host: defaultProxyHost}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return spec, nil
	}
	host, port, found := strings.Cut(raw, ":")
	if host = strings.TrimSpace(host); host != "" {
		spec.host = host
	}
	if !found {
		return spec, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || n < 0 || n > 65535 {
		return nil, usageError{msg: fmt.Sprintf("invalid --proxy port %q (0 picks a free port)", port)}
	}
	spec.port = n
	return spec, nil
}

// resolve turns the spec into the concrete endpoint shape the core resolver
// needs. Port 0 is settled here, in presentation, because only the process that
// will bind the port can honestly claim it is free.
func (p *proxySpec) resolve() (*phases.LocalProxy, error) {
	if p == nil {
		return nil, nil
	}
	port := p.port
	if port == 0 {
		free, err := availableProxyPort(12000)
		if err != nil {
			return nil, err
		}
		port = free
	}
	return &phases.LocalProxy{Host: p.host, Port: port}, nil
}

// parseTierFlag reads --target, the NKI tier. It is deliberately distinct from
// the global -t: one selects a service, the other selects development | preview
// | production.
func parseTierFlag(args []string) (string, []string, error) {
	tier := ""
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--target" && i+1 < len(args):
			tier = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(a, "--target="):
			tier = strings.TrimSpace(strings.TrimPrefix(a, "--target="))
		default:
			rest = append(rest, a)
		}
	}
	switch tier {
	case "", "development", "preview", "production":
		return tier, rest, nil
	default:
		return "", nil, usageError{msg: fmt.Sprintf("invalid --target %q (want development|preview|production)", tier)}
	}
}

// groupFlags is the input shared by plan, build and up: which services, which
// variable overlays, which tier, and whether routed services get a local public
// endpoint. Keeping one parser for the three is what makes `plan` an honest dry
// run of `up` — they cannot drift apart if they read the same argv.
type groupFlags struct {
	services  []serviceSpec
	variables map[string]string
	tier      string

	// proxy is already settled: the port is a number by the time anyone reads
	// it, so plan and up describe the same endpoint rather than each picking
	// their own "free" one.
	proxy *phases.LocalProxy
}

func parseGroupFlags(args []string) (groupFlags, []string, error) {
	var out groupFlags
	specs, rest, err := parseServiceFlags(args)
	if err != nil {
		return out, nil, err
	}
	out.variables, rest, err = parseVariableFlags(rest)
	if err != nil {
		return out, nil, err
	}
	out.tier, rest, err = parseTierFlag(rest)
	if err != nil {
		return out, nil, err
	}
	proxy, rest, err := parseProxyFlag(rest)
	if err != nil {
		return out, nil, err
	}
	if out.proxy, err = proxy.resolve(); err != nil {
		return out, nil, err
	}
	if len(specs) == 0 {
		spec, err := defaultServiceSpec()
		if err != nil {
			return out, nil, err
		}
		specs = []serviceSpec{spec}
	}
	out.services, err = resolveServiceSpecs(specs)
	if err != nil {
		return out, nil, err
	}
	return out, rest, nil
}
