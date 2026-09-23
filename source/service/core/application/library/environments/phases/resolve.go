// Package phases holds the composable steps of bringing up an environment group.
//
// Both consumers of the environments port build on these: the platform boot use
// case (orchestrator/capabilities/environments/boot) and the nkfile devtool. What
// lives here is what both genuinely share — group-level wiring resolution and the
// per-service boot/script steps. What does NOT live here is anything platform-only:
// clearing the workspace, git clone, branch materialization and PR creation stay in
// the platform use case, because the devtool bind-mounts the developer's real working
// tree and must not be able to reach that code path at all.
package phases

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	environments "naokiagents/service/core/application/library/environments"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
)

// endpoints turns service bindings into NKI endpoints, choosing the public shape.
//
// Without a local proxy this is the platform shape: the endpoint carries RouteID
// and the resolver renders {RouteID}.naoki.{domain} from it. With one, the
// endpoint carries a concrete host/port/URL instead, which the resolver prefers
// over the domain — that is what PublicURL/PublicHost/PublicPort exist for.
func endpoints(bindings map[string]environments.ServiceBinding, opts ResolveOptions) []environments.NkiEndpoint {
	base := environments.NkiEndpointsFromBindings(bindings)

	if !opts.LocalProxy.valid() {
		if opts.EnvironmentDomain == "" && opts.PublicBaseURL == "" {
			// No edge of any kind: the group is internal-only. RouteID is what
			// the resolver turns into a public hostname, so carrying it here
			// would invent a URL nothing is listening on.
			for i := range base {
				base[i].RouteID = ""
			}
		}
		return base
	}

	host := strings.TrimSpace(opts.LocalProxy.Host)
	for i, ep := range base {
		if ep.RouteID == "" {
			// Internal-only service: no public face to point at the proxy.
			continue
		}
		// The slug names the host, not the RouteID. RouteID is a fresh UUID on
		// every resolve, which is right for the platform — each preview must get
		// an unguessable hostname nobody can enumerate — and wrong here: a local
		// group re-resolves on every command, so a RouteID host would make `plan`
		// print a URL that `up` never serves, and change on every boot. Slugs are
		// already unique in the group (AssertUniqueContainerNames checks every
		// ${nki.service.<slug>.*} claim), so {slug}.{host} is stable and safe.
		base[i].PublicHost = ep.Slug + "." + host
		base[i].PublicPort = opts.LocalProxy.Port
		base[i].PublicURL = "http://" + base[i].PublicHost + ":" + strconv.Itoa(opts.LocalProxy.Port)
	}
	return base
}

// ResolveOptions carries the public-endpoint shape of the environment group.
// The zero value resolves an internal-only group: services still get their
// NKI__SERVICE__*__NET_* wiring, but no public URLs.
type ResolveOptions struct {
	// EnvironmentDomain is the platform environments domain ({route}.naoki.{domain}).
	EnvironmentDomain string

	// PublicBaseURL is the public edge base URL.
	PublicBaseURL string

	// Target is the NKI tier: development | preview | production.
	Target string

	// LocalProxy, when set, replaces the platform edge with a proxy on the
	// developer's machine, so routed services resolve to
	// {RouteID}.{Host}:{Port} instead of the platform domain. Set by the nkfile
	// devtool's --proxy; nil on the platform.
	LocalProxy *LocalProxy
}

// LocalProxy is a group-level reverse proxy reachable from the host, used in
// place of the platform edge.
type LocalProxy struct {
	// Host is the wildcard base hostname, e.g. "service.localhost". Routed
	// services are addressed as {RouteID}.{Host}.
	Host string

	// Port is the host port the proxy listens on. Must already be a concrete
	// port — resolving "pick a free one" is the caller's job, because only the
	// caller can bind it.
	Port int
}

func (p *LocalProxy) valid() bool {
	return p != nil && strings.TrimSpace(p.Host) != "" && p.Port > 0
}

// Entry describes the group's entry service — the one a readiness probe targets.
type Entry struct {
	Workspace proclib.Workspace
	Key       string

	// Port is the entry service's primary listen port, or 0 when it declares no
	// IMAGE.PORTS. A port-less entry is legitimate — a worker or a CLI image has
	// nothing to listen on — and simply means the group has no readiness probe.
	// See Entry.Probeable.
	Port int

	// HealthPath is the HTTP path used for readiness on Port. Empty when Port is 0.
	HealthPath string
}

// Probeable reports whether the entry service exposes something to wait on.
// When false, callers must skip readiness rather than treat it as a failure.
func (e Entry) Probeable() bool { return e.Port > 0 }

// Group is the resolved group-level wiring: service identities, port bindings,
// public route ids, peer URLs and the NKI resolver. It is derived purely from the
// NAOKIFILEs plus ResolveOptions — no containers exist yet.
type Group struct {
	Workspaces []proclib.Workspace
	Bindings   map[string]environments.ServiceBinding
	Peers      map[string]string
	NKI        *environments.NkiResolver
	Entry      Entry
}

// Resolve computes the group-level wiring for workspaces. It allocates service
// bindings (slug, container ports, public route id), peer service URLs and the
// group-scoped NKI resolver, and identifies the entry service.
//
// Resolve performs no I/O and boots nothing.
func Resolve(workspaces []proclib.Workspace, opts ResolveOptions) (Group, error) {
	if len(workspaces) == 0 {
		return Group{}, errors.New("phases: no workspaces to resolve")
	}
	if err := environments.AssertUniqueContainerNames(workspaces); err != nil {
		return Group{}, err
	}
	bindings, err := environments.AssignServiceBindings(workspaces)
	if err != nil {
		return Group{}, err
	}
	entry := environments.EntryWorkspace(workspaces)
	entryKey := environments.ServiceName(environments.Service{ShortName: entry.ShortName, Naoki: entry.Naoki})
	entryPort, err := entry.Naoki.Image.PrimaryPort()
	if err != nil {
		return Group{}, fmt.Errorf("entry %s: %w", entryKey, err)
	}
	peers, err := environments.PeerServiceEnv(workspaces)
	if err != nil {
		return Group{}, err
	}
	// Group-scoped: slug → NKI__SERVICE__* names / net alias; RouteID → public URL values.
	nki := environments.NewNkiResolver(
		opts.EnvironmentDomain,
		opts.PublicBaseURL,
		opts.Target,
		endpoints(bindings, opts),
	)
	return Group{
		Workspaces: workspaces,
		Bindings:   bindings,
		Peers:      peers,
		NKI:        nki,
		Entry: Entry{
			Workspace:  entry,
			Key:        entryKey,
			Port:       int(entryPort),
			HealthPath: environments.HealthCheckPath(entry, int(entryPort)),
		},
	}, nil
}
