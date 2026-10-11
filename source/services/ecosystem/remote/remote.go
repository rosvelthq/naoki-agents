package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/transport"
)

type config struct {
	provisionTimeout time.Duration
	requestTimeout   time.Duration
	destroyTimeout   time.Duration
	ttlMinutes       int
	pullHost         string
	pullRepo         string
}

// Option configures a remote ecosystem driver.
type Option func(*config)

// WithProvisionTimeout bounds Provision, which boots machines and takes far
// longer than every other call. Zero leaves it to the context alone.
func WithProvisionTimeout(d time.Duration) Option {
	return func(c *config) { c.provisionTimeout = d }
}

// WithRequestTimeout bounds the short calls — Inspect, Exists and RunTool — the
// ones that ask the node a question rather than making it do work. Zero leaves
// them to the context alone.
func WithRequestTimeout(d time.Duration) Option {
	return func(c *config) { c.requestTimeout = d }
}

// WithDestroyTimeout bounds Destroy, which tears machines down and is slower
// than a question but faster than a boot. Zero leaves it to the context alone.
func WithDestroyTimeout(d time.Duration) Option {
	return func(c *config) { c.destroyTimeout = d }
}

// WithTTLMinutes fixes the ecosystem TTL this driver sends, ignoring Spec.TTL.
//
// It exists to preserve behaviour, not because it is right. The legacy driver on
// this substrate sent one configured number for every ecosystem and dropped the
// caller's TTL on the floor; honouring Spec.TTL instead would take the product's
// own 24h and hand it to a node whose dnsmasq leak retains a /24 per project for
// as long as the ecosystem lives. That is a twelvefold change in how long a
// project holds an address range, arriving as a side effect of a refactor.
//
// Zero leaves Spec.TTL alone, which is what the contract's CapTTL means and what
// this should become once the leak is deployed and someone decides the number.
func WithTTLMinutes(n int) Option {
	return func(c *config) { c.ttlMinutes = n }
}

// WithPullRefBase qualifies bare sha256 digests into host/repository@sha256:…
// before they reach the node.
//
// The image builder can hand out a digest with no registry in front of it — the
// ECS stub does exactly that — and a node asked to pull a bare digest has nowhere
// to pull it from. The legacy driver on this substrate qualifies them the same
// way, so leaving it out here would break image pulls the day this driver takes
// over. Anything already qualified, and anything that is not a bare digest, is
// passed through untouched.
func WithPullRefBase(host, repository string) Option {
	return func(c *config) {
		c.pullHost = strings.TrimSpace(host)
		c.pullRepo = strings.Trim(strings.TrimSpace(repository), "/")
	}
}

// New builds a driver against the nknode at baseURL, which must be an absolute
// http or https URL with no path.
func New(baseURL string, opts ...Option) (*Driver, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, "New", "base url is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, ecosystem.Wrap(ecosystem.CodeInvalid, "New", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, "New", "base url scheme %q is not http or https", parsed.Scheme)
	}
	if parsed.Host == "" {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, "New", "base url %q has no host", baseURL)
	}
	config := config{
		provisionTimeout: 10 * time.Minute,
		requestTimeout:   30 * time.Second,
		destroyTimeout:   3 * time.Minute,
	}
	for _, opt := range opts {
		opt(&config)
	}
	return &Driver{
		// No injection point on purpose: the tests drive this against an
		// httptest server over real HTTP, which exercises the transport instead of
		// replacing it. The client this builds is described in transport.New.
		client:           transport.New(nil),
		baseURL:          trimmed,
		provisionTimeout: config.provisionTimeout,
		requestTimeout:   config.requestTimeout,
		destroyTimeout:   config.destroyTimeout,
		ttlMinutes:       config.ttlMinutes,
		pullHost:         config.pullHost,
		pullRepo:         config.pullRepo,
		decl:             effectiveDeclaration(config.ttlMinutes),
	}, nil
}

// mib is the unit both scalar fields on the wire are quantised to.
const mib = 1024 * 1024

// remoteMaxTTLMinutes is the largest TTL the protocol can carry. Beyond it a
// request is refused rather than capped, because a caller that asked for a day
// and got an hour cannot tell.
const remoteMaxTTLMinutes = 7 * 24 * 60

// remoteDerivedExecCap bounds a timeout this driver derives from the context
// deadline, mirroring what the current adapter does. It deliberately does not
// bound a timeout the caller stated: the protocol has no ceiling of its own,
// and quietly shortening a stated timeout would make the call fail earlier than
// the caller asked and look like the command's fault.
const remoteDerivedExecCap = 900

// remoteDefaultExecSeconds is what the current adapter sends when nothing
// bounds the call.
const remoteDefaultExecSeconds = 120

// Driver maps the public ecosystem contract to the nknode wire protocol.
type Driver struct {
	client           *transport.Client
	baseURL          string
	provisionTimeout time.Duration
	requestTimeout   time.Duration
	destroyTimeout   time.Duration
	ttlMinutes       int
	pullHost         string
	pullRepo         string

	// decl is what this driver actually honours, given its configuration. Every
	// Require below reads it rather than the package-level declaration: a gate
	// that checked a capability the adapter does not report would accept what
	// the declaration says it refuses.
	decl ecosystem.Declaration
}

// pullRef qualifies a bare sha256 digest against the configured registry base.
// Everything else — a tag, an already-qualified digest, an empty string, or any
// ref at all when no base is configured — is returned unchanged.
func (r *Driver) pullRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || r.pullHost == "" || r.pullRepo == "" {
		return ref
	}
	if strings.Contains(ref, "@") {
		return ref
	}
	if strings.HasPrefix(ref, "sha256:") {
		return r.pullHost + "/" + r.pullRepo + "@" + ref
	}
	return ref
}

var (
	_ ecosystem.Ecosystem  = (*Driver)(nil)
	_ ecosystem.RunsTools  = (*Driver)(nil)
	_ ecosystem.Reaches    = (*Driver)(nil)
	_ ecosystem.Reconciles = (*Driver)(nil)
)

// remoteDeclaration is what this protocol can actually honour. Every absence
// is a field the wire has no room for, or a guarantee it cannot make:
//
//   - no CapFractionalCPU: cpu on the wire is a count of virtual CPUs.
//   - no CapNoNet, no CapHostNet: every unit lands on the project's bridge.
//   - no CapAliases: the node derives DNS from the unit name and the namespace.
//   - no CapHostMounts: WireMount has a path inside the unit and nothing else.
//   - no CapFixedPublishedPorts: WirePort cannot ask for an outside port.
//   - no CapLabels, and therefore no CapMaintenance: there is no label field,
//     and the only listing the protocol offers needs the project id you are
//     looking for, which is a lookup rather than discovery.
//   - no CapCopyPath: there is no endpoint for it.
//   - no CapBootCommand: the wire has command and workingDir, and nknode's
//     boot path reads neither. Sending them would be the silent drop this
//     contract exists to remove, so this driver refuses them instead.
//   - no CapIncarnationRefs: see the capability's own comment.
//
// The host hands this driver out as the whole service, so every optional
// interface must be present even where the capability is not declared.
var (
	_ ecosystem.Ecosystem  = (*Driver)(nil)
	_ ecosystem.RunsTools  = (*Driver)(nil)
	_ ecosystem.Reaches    = (*Driver)(nil)
	_ ecosystem.Reconciles = (*Driver)(nil)
	_ ecosystem.Maintains  = (*Driver)(nil)
)

var remoteDeclaration = ecosystem.Declaration{
	Driver: "remote",
	Capabilities: []ecosystem.Capability{
		ecosystem.CapTTL,
		ecosystem.CapBridgeNet,
		ecosystem.CapPublishedPorts,
		ecosystem.CapDiskLimit,
		ecosystem.CapTools,
		// The environment response carries host, publishedHost, containerPorts and
		// publishedPorts, which is everything the legacy driver derives a dialable
		// address from today — one GET, the same GET.
		ecosystem.CapDialAddress,
		// The node is the state, so a 404 from it is a fact that outlives this
		// process. That is what the reconciler needs and what an in-process
		// registry cannot promise.
		ecosystem.CapExistenceCheck,
	},
}

// Declaration reports what this driver honours.
//
// CapTTL drops out when a fixed TTL is configured, and that is not a detail: the
// contract defines CapTTL as "honours Spec.TTL", so a driver that replaces the
// caller's value must not claim it. Declaring it anyway is the exact failure this
// whole contract exists to remove — a capability that reads as supported and
// silently does something else. The conformance suite would not have caught it
// either: its CapTTL probe checks that a spec carrying a TTL is accepted, not
// that the number survives.
func (r *Driver) Declaration() ecosystem.Declaration { return r.decl }

// effectiveDeclaration drops CapTTL when a fixed TTL is configured. The contract
// defines CapTTL as "honours Spec.TTL", and a driver that replaces the caller's
// value does not.
func effectiveDeclaration(ttlMinutes int) ecosystem.Declaration {
	if ttlMinutes <= 0 {
		return remoteDeclaration
	}
	decl := remoteDeclaration
	decl.Capabilities = make([]ecosystem.Capability, 0, len(remoteDeclaration.Capabilities))
	for _, c := range remoteDeclaration.Capabilities {
		if c != ecosystem.CapTTL {
			decl.Capabilities = append(decl.Capabilities, c)
		}
	}
	return decl
}

// Provision brings up every unit in spec under spec.Name.
//
// The protocol answers a failed provision with HTTP 202 and a body whose
// status says "failed", so success here is decided by the body, never by the
// status line. On that failure the node has already rolled back what this call
// added, but the ecosystem may predate the call, so the returned Provisioned
// still carries the ref: the caller can Inspect or Destroy it.
func (r *Driver) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	const op = "Provision"

	body, err := r.provisionRequest(spec)
	if err != nil {
		return ecosystem.Provisioned{}, err
	}

	var out ecosystem.WireEcosystem
	ref := ecosystem.Provisioned{Ref: ecosystem.EcosystemRef(spec.Name)}
	callErr := r.call(ctx, op, http.MethodPost, r.ecosystemURL(spec.Name), body, &out, r.provisionTimeout)
	if callErr != nil {
		return ref, callErr
	}
	return r.readEcosystem(op, spec.Name, out)
}

// Inspect reads an ecosystem back. A gone ecosystem is CodeNotFound.
func (r *Driver) Inspect(ctx context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
	const op = "Inspect"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "ecosystem ref is required")
	}
	var out ecosystem.WireEcosystem
	if err := r.call(ctx, op, http.MethodGet, r.ecosystemURL(id), nil, &out, r.requestTimeout); err != nil {
		return ecosystem.Provisioned{}, err
	}
	return r.readEcosystem(op, id, out)
}

// Exists reports whether the node still owns the ecosystem. A 404 is false with
// no error, which is the answer a reconciler acts on; anything else is an error,
// because a reconciler that reads a timeout as "gone" destroys what is running.
func (r *Driver) Exists(ctx context.Context, ref ecosystem.EcosystemRef) (bool, error) {
	const op = "Exists"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return false, ecosystem.Errorf(ecosystem.CodeInvalid, op, "ecosystem ref is required")
	}
	var out ecosystem.WireEcosystem
	err := r.call(ctx, op, http.MethodGet, r.ecosystemURL(id), nil, &out, r.requestTimeout)
	if err == nil {
		return true, nil
	}
	if ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		return false, nil
	}
	return false, err
}

// DialAddress answers where one unit's port can be reached, from the same GET the
// legacy driver uses. A unit the node does not report is CodeNotFound, and a port
// it reports no binding for is CodeNotFound too: the caller asked about a port that
// is not published, and telling it "not found" is the only answer that does not
// invent a socket.
//
// One deliberate difference from the driver this replaces. When the node names no
// publishedHost, the legacy driver substitutes 127.0.0.1 — which is right only when
// the node shares a machine with the caller, and silently wrong otherwise. This
// substitutes the host of the node's own base URL, which is the same value whenever
// the legacy default was correct, and the correct one when it was not. Nothing that
// works today changes; a deployment where the node is elsewhere stops being wrong.
func (r *Driver) DialAddress(ctx context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error) {
	const op = "DialAddress"
	id, name, err := splitUnitRef(op, ref)
	if err != nil {
		return "", err
	}
	if unitPort == 0 {
		return "", ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit port is required")
	}

	var out ecosystem.WireEcosystem
	if err := r.call(ctx, op, http.MethodGet, r.ecosystemURL(id), nil, &out, r.requestTimeout); err != nil {
		return "", err
	}
	for _, u := range out.Units {
		if u.Name != name {
			continue
		}
		addr := address(u)
		for _, b := range addr.Ports {
			if b.UnitPort != unitPort {
				continue
			}
			// Published wins: it is the side of the boundary this process is on.
			// The unit's own host answers the unit's own port, and the node
			// republishes it under another number for everyone outside.
			if b.PublishedPort != 0 {
				return net.JoinHostPort(r.publishedHost(addr), strconv.Itoa(int(b.PublishedPort))), nil
			}
			if host := strings.TrimSpace(addr.Host); host != "" {
				return net.JoinHostPort(host, strconv.Itoa(int(b.UnitPort))), nil
			}
			return "", ecosystem.Errorf(ecosystem.CodeNotFound, op,
				"node reports port %d of unit %q with no host to reach it at", unitPort, name)
		}
		return "", ecosystem.Errorf(ecosystem.CodeNotFound, op,
			"node reports no binding for port %d of unit %q", unitPort, name)
	}
	return "", ecosystem.Errorf(ecosystem.CodeNotFound, op, "ecosystem %q has no unit %q", id, name)
}

// publishedHost is where the outside of the node is, for a unit whose port the
// node republished. See DialAddress on why the fallback is the node's own host and
// not a literal loopback address.
func (r *Driver) publishedHost(addr ecosystem.Address) string {
	if host := strings.TrimSpace(addr.PublishedHost); host != "" {
		return host
	}
	if parsed, err := url.Parse(r.baseURL); err == nil {
		if host := parsed.Hostname(); host != "" {
			return host
		}
	}
	return strings.TrimSpace(addr.Host)
}

// Destroy releases the ecosystem. Destroying what is already gone returns nil.
func (r *Driver) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	const op = "Destroy"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return ecosystem.Errorf(ecosystem.CodeInvalid, op, "ecosystem ref is required")
	}
	err := r.call(ctx, op, http.MethodDelete, r.ecosystemURL(id), nil, nil, r.destroyTimeout)
	if ecosystem.IsCode(err, ecosystem.CodeNotFound) {
		return nil
	}
	return err
}

// Exec runs a command in one unit and waits for it.
func (r *Driver) Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	const op = "Exec"
	id, name, err := splitUnitRef(op, ref)
	if err != nil {
		return ecosystem.ExecResult{}, err
	}
	if len(cmd.Argv) == 0 {
		return ecosystem.ExecResult{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "command argv is required")
	}
	seconds, err := execSeconds(ctx, op, cmd.Timeout)
	if err != nil {
		return ecosystem.ExecResult{}, err
	}

	body := ecosystem.WireExecRequest{Argv: cmd.Argv, WorkDir: cmd.WorkDir, TimeoutSeconds: seconds}
	var out ecosystem.WireExecResult
	endpoint := r.unitURL(id, name) + "/exec"
	if err := r.call(ctx, op, http.MethodPost, endpoint, body, &out, time.Duration(seconds)*time.Second); err != nil {
		return ecosystem.ExecResult{}, err
	}
	if msg := strings.TrimSpace(out.Error); msg != "" {
		return ecosystem.ExecResult{}, codedError(op, out.Code, msg)
	}
	return ecosystem.ExecResult{ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}, nil
}

// RunTool calls one of the unit's tools. A tool the unit does not have is
// CodeUnsupported, which is the code ErrToolUnsupported maps to.
func (r *Driver) RunTool(ctx context.Context, ref ecosystem.UnitRef, name string, args []byte) (ecosystem.ToolResult, error) {
	const op = "RunTool"
	id, unit, err := splitUnitRef(op, ref)
	if err != nil {
		return ecosystem.ToolResult{}, err
	}
	tool := strings.TrimSpace(name)
	if tool == "" {
		return ecosystem.ToolResult{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "tool name is required")
	}
	if len(args) == 0 {
		args = []byte(`{}`)
	}

	var out ecosystem.ToolResult
	endpoint := r.unitURL(id, unit) + "/tools/" + url.PathEscape(tool)
	resp, err := r.client.Do(ctx, http.MethodPost, endpoint, args, r.requestTimeout)
	if err != nil {
		return ecosystem.ToolResult{}, transportError(op, err)
	}
	if res, ok := toolRefusal(resp.Status, resp.Body); ok {
		// The tool ran and said no. nkpod answers that with 422 and the
		// result itself as the body, and the node forwards both: it is the
		// tool's answer for the model, not a failure of the call.
		return res, nil
	}
	err = decodeResponse(op, resp.Status, resp.Body, &out)
	if err != nil {
		// A node that predates the code field answers 404 for all three of
		// "no such tool", "no such unit" and "no such ecosystem". Collapsing
		// them into CodeUnsupported is what the old client did, and it reads a
		// destroyed ecosystem as a missing feature. Honour the code when the
		// node sends one; fall back to the old collapse only when it does not,
		// because then there is genuinely nothing to tell them apart with.
		var e *ecosystem.Error
		if errors.As(err, &e) && e.Code == ecosystem.CodeNotFound && e.CodeFromStatus() {
			return ecosystem.ToolResult{}, ecosystem.Errorf(ecosystem.CodeUnsupported, op, "unit %q has no tool %q", unit, tool)
		}
		return ecosystem.ToolResult{}, err
	}
	return out, nil
}

// List, Remove and PruneOrphanNets are Maintains, and all three refuse.
//
// The wire has no label field, so this driver declares neither CapLabels nor
// CapMaintenance and cannot honour discovery by label. Refusing is the contract's
// answer for an undeclared capability, and it is what the product already gets on
// this substrate: the legacy microvm driver declares neither either, so the bridge
// answers UNSUPPORTED for these three today.
//
// They exist as methods so the host can hand this driver out as the whole service
// without a type assert. An undeclared capability is a refusal, never a gap in the
// method set.
func (r *Driver) List(context.Context, map[string]string) ([]ecosystem.Listed, error) {
	const op = "List"
	return nil, r.decl.Require(ecosystem.CapMaintenance, op)
}

func (r *Driver) Remove(context.Context, ecosystem.UnitRef) error {
	const op = "Remove"
	return r.decl.Require(ecosystem.CapMaintenance, op)
}

func (r *Driver) PruneOrphanNets(context.Context) error {
	const op = "PruneOrphanNets"
	return r.decl.Require(ecosystem.CapMaintenance, op)
}

// provisionRequest translates a Spec, refusing everything this protocol cannot
// carry instead of dropping it.
func (r *Driver) provisionRequest(spec ecosystem.Spec) (ecosystem.WireProvisionRequest, error) {
	const op = "Provision"
	if strings.TrimSpace(spec.Name) == "" {
		return ecosystem.WireProvisionRequest{}, ecosystem.Errorf(ecosystem.CodeInvalid, op,
			"spec name is required: it is the ecosystem's identity on the wire")
	}
	if len(spec.Units) == 0 {
		return ecosystem.WireProvisionRequest{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "spec has no units")
	}
	if len(spec.Labels) > 0 {
		if err := r.decl.Require(ecosystem.CapLabels, op); err != nil {
			return ecosystem.WireProvisionRequest{}, err
		}
	}
	minutes, err := ttlMinutes(op, spec.TTL)
	if err != nil {
		return ecosystem.WireProvisionRequest{}, err
	}
	if r.ttlMinutes > 0 {
		// The declaration drops CapTTL in this configuration, and the contract says
		// an undeclared capability is refused rather than dropped — "a capability
		// that is silently dropped is worse than one that is missing", in the
		// conformance suite's own words. So a caller that states a TTL is told no
		// instead of being handed a different number without being told.
		if spec.TTL != 0 {
			if err := r.decl.Require(ecosystem.CapTTL, op); err != nil {
				return ecosystem.WireProvisionRequest{}, err
			}
		}
		minutes = r.ttlMinutes
	}

	seen := make(map[string]struct{}, len(spec.Units))
	units := make([]ecosystem.WireUnitSpec, 0, len(spec.Units))
	for _, unit := range spec.Units {
		name := strings.TrimSpace(unit.Name)
		if name == "" {
			return ecosystem.WireProvisionRequest{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit name is required")
		}
		if _, dup := seen[name]; dup {
			return ecosystem.WireProvisionRequest{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "duplicate unit name %q", name)
		}
		seen[name] = struct{}{}
		wired, err := r.unitSpec(op, unit)
		if err != nil {
			return ecosystem.WireProvisionRequest{}, err
		}
		units = append(units, wired)
	}
	return ecosystem.WireProvisionRequest{Units: units, TTLMinutes: minutes}, nil
}

func (r *Driver) unitSpec(op string, unit ecosystem.Unit) (ecosystem.WireUnitSpec, error) {
	if strings.TrimSpace(unit.Image) == "" {
		return ecosystem.WireUnitSpec{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit %q has no image", unit.Name)
	}
	if err := unit.Net.Validate(); err != nil {
		return ecosystem.WireUnitSpec{}, err
	}
	switch unit.Net {
	case ecosystem.NetBridge:
	case ecosystem.NetNone:
		if err := r.decl.Require(ecosystem.CapNoNet, op); err != nil {
			return ecosystem.WireUnitSpec{}, err
		}
	case ecosystem.NetHost:
		if err := r.decl.Require(ecosystem.CapHostNet, op); err != nil {
			return ecosystem.WireUnitSpec{}, err
		}
	}
	if len(unit.Aliases) > 0 {
		if err := r.decl.Require(ecosystem.CapAliases, op); err != nil {
			return ecosystem.WireUnitSpec{}, err
		}
	}
	if len(unit.Command) > 0 || strings.TrimSpace(unit.WorkingDir) != "" {
		if err := r.decl.Require(ecosystem.CapBootCommand, op); err != nil {
			return ecosystem.WireUnitSpec{}, err
		}
	}
	if len(unit.Labels) > 0 {
		if err := r.decl.Require(ecosystem.CapLabels, op); err != nil {
			return ecosystem.WireUnitSpec{}, err
		}
	}

	ports := make([]ecosystem.WirePort, 0, len(unit.Ports))
	for _, p := range unit.Ports {
		if p.Port == 0 {
			return ecosystem.WireUnitSpec{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit %q declares port 0", unit.Name)
		}
		if p.PublishedPort != 0 {
			if err := r.decl.Require(ecosystem.CapFixedPublishedPorts, op); err != nil {
				return ecosystem.WireUnitSpec{}, err
			}
		}
		ports = append(ports, ecosystem.WirePort{Port: int(p.Port), Protocol: p.Protocol})
	}

	mounts := make([]ecosystem.WireMount, 0, len(unit.Mounts))
	for _, m := range unit.Mounts {
		if strings.TrimSpace(m.HostPath) != "" {
			if err := r.decl.Require(ecosystem.CapHostMounts, op); err != nil {
				return ecosystem.WireUnitSpec{}, err
			}
		}
		if strings.TrimSpace(m.Path) == "" {
			return ecosystem.WireUnitSpec{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit %q has a mount with no path", unit.Name)
		}
		mounts = append(mounts, ecosystem.WireMount{Path: m.Path, Ephemeral: m.Ephemeral, ReadOnly: m.ReadOnly})
	}

	cpu, memory, disk, err := r.limits(op, unit)
	if err != nil {
		return ecosystem.WireUnitSpec{}, err
	}

	out := ecosystem.WireUnitSpec{
		Name:         strings.TrimSpace(unit.Name),
		Image:        r.pullRef(unit.Image),
		Ports:        ports,
		CPU:          cpu,
		Memory:       memory,
		Env:          unit.Env,
		RootfsSizeMB: disk,
	}
	if len(mounts) > 0 {
		out.Mounts = mounts
	}
	return out, nil
}

// limits quantises the three scalars, refusing any value the protocol would
// silently round. The node truncates memory to whole MiB and cores to whole
// integers, so a value that is not already whole becomes less than was asked
// for, and nothing in the response says so.
func (r *Driver) limits(op string, unit ecosystem.Unit) (cpu, memory, disk int, err error) {
	l := unit.Limits
	if l.CPUMillis < 0 || l.MemoryMiB < 0 || l.DiskMiB < 0 {
		return 0, 0, 0, ecosystem.Errorf(ecosystem.CodeInvalid, op,
			"unit %q asks for a negative limit", unit.Name)
	}
	if l.CPUMillis != 0 {
		if l.CPUMillis%1000 != 0 {
			// Not CodeInvalid: docker serves this spec exactly. What is missing
			// is a capability, and saying so tells the caller another driver
			// would do it.
			if err := r.decl.Require(ecosystem.CapFractionalCPU, op); err != nil {
				return 0, 0, 0, ecosystem.Errorf(ecosystem.CodeUnsupported, op,
					"unit %q asks for %dm of CPU: this driver's number is a count of whole "+
						"virtual CPUs, so a fraction has no meaning and it will not round",
					unit.Name, l.CPUMillis)
			}
		}
		cpu = l.CPUMillis / 1000
	}
	if l.MemoryMiB != 0 {
		// The wire field is bytes despite its name; see WireUnitSpec.Memory.
		if l.MemoryMiB > math.MaxInt/mib {
			return 0, 0, 0, ecosystem.Errorf(ecosystem.CodeInvalid, op,
				"unit %q asks for %d MiB of memory, more than an int of bytes can carry",
				unit.Name, l.MemoryMiB)
		}
		memory = l.MemoryMiB * mib
	}
	// The wire field is already MiB.
	disk = l.DiskMiB
	return cpu, memory, disk, nil
}

// ttlMinutes converts a TTL, refusing anything the protocol cannot say exactly.
func ttlMinutes(op string, ttl time.Duration) (int, error) {
	switch {
	case ttl == 0:
		return 0, nil
	case ttl < 0:
		return 0, ecosystem.Errorf(ecosystem.CodeInvalid, op, "negative ttl %s", ttl)
	case ttl%time.Minute != 0:
		return 0, ecosystem.Errorf(ecosystem.CodeInvalid, op,
			"ttl %s is not whole minutes: this driver carries whole minutes and will not round", ttl)
	}
	minutes := int(ttl / time.Minute)
	if minutes > remoteMaxTTLMinutes {
		return 0, ecosystem.Errorf(ecosystem.CodeInvalid, op, "ttl %s exceeds the protocol's ceiling of %d minutes",
			ttl, remoteMaxTTLMinutes)
	}
	return minutes, nil
}

// execSeconds picks the timeout to put on the wire. An explicit Command.Timeout
// wins; otherwise the context deadline bounds it; otherwise the protocol's
// default. Rounding up is safe here in a way rounding a memory limit is not:
// the caller waits no less than it asked.
func execSeconds(ctx context.Context, op string, timeout time.Duration) (int, error) {
	if timeout < 0 {
		return 0, ecosystem.Errorf(ecosystem.CodeInvalid, op, "negative timeout %s", timeout)
	}
	if timeout > 0 {
		seconds := int(math.Ceil(timeout.Seconds()))
		if seconds < 1 {
			seconds = 1
		}
		return seconds, nil
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return remoteDefaultExecSeconds, nil
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return 0, ecosystem.Wrap(ecosystem.CodeUnavailable, op, context.DeadlineExceeded)
	}
	seconds := int(math.Ceil(remaining.Seconds()))
	if seconds > remoteDerivedExecCap {
		seconds = remoteDerivedExecCap
	}
	if seconds < 1 {
		seconds = 1
	}
	return seconds, nil
}

// readEcosystem turns a response body into Provisioned, or into the error the
// body describes. A body that says "failed" is a failure however healthy the
// status line looked.
func (r *Driver) readEcosystem(op, id string, w ecosystem.WireEcosystem) (ecosystem.Provisioned, error) {
	out := ecosystem.Provisioned{Ref: ecosystem.EcosystemRef(id), Status: ecosystem.StatusActive}
	if w.Status != ecosystem.WireStatusRunning {
		msg := strings.TrimSpace(w.Error)
		if msg == "" {
			msg = fmt.Sprintf("ecosystem %q reported status %q", id, w.Status)
		}
		return out, codedError(op, w.Code, msg)
	}
	units := make([]ecosystem.ProvisionedUnit, 0, len(w.Units))
	for _, u := range w.Units {
		if u.Status != ecosystem.WireStatusRunning {
			msg := strings.TrimSpace(u.Error)
			if msg == "" {
				msg = fmt.Sprintf("unit %q reported status %q", u.Name, u.Status)
			}
			return out, codedError(op, u.Code, msg)
		}
		units = append(units, ecosystem.ProvisionedUnit{
			Name:    u.Name,
			Ref:     unitRef(id, u.Name),
			Status:  ecosystem.StatusActive,
			Address: address(u),
		})
	}
	out.Units = units
	return out, nil
}

// address maps one unit's reachability. It reports what the node reported and
// invents nothing: when the node names no published host there is none, and
// guessing one (today's adapter falls back to 127.0.0.1, which is only right
// when the node shares a machine with its caller) is the caller's policy, not
// the protocol's.
func address(u ecosystem.WireUnit) ecosystem.Address {
	inside := u.ContainerPorts
	if len(inside) == 0 {
		inside = u.Ports
	}
	bindings := make([]ecosystem.PortBinding, 0, len(inside))
	for i, p := range inside {
		if p <= 0 || p > math.MaxUint16 {
			continue
		}
		b := ecosystem.PortBinding{UnitPort: uint16(p), Protocol: "tcp"}
		// PublishedPorts is index-parallel to the ports inside the unit.
		if i < len(u.PublishedPorts) && u.PublishedPorts[i] > 0 && u.PublishedPorts[i] <= math.MaxUint16 {
			b.PublishedPort = uint16(u.PublishedPorts[i])
		}
		bindings = append(bindings, b)
	}
	addr := ecosystem.Address{
		Host:          strings.TrimSpace(u.Host),
		PublishedHost: strings.TrimSpace(u.PublishedHost),
		Endpoint:      strings.TrimSpace(u.Endpoint),
	}
	if len(bindings) > 0 {
		addr.Ports = bindings
	}
	return addr
}

// codedError builds the error a coded body describes. A body with no code, or
// one this build does not know, is CodeInternal: reading a typo as a code a
// caller branches on is worse than giving up.
func codedError(op string, code ecosystem.Code, message string) *ecosystem.Error {
	return ecosystem.WireError{Code: code, Message: message}.Err(op)
}

// unitRef encodes the two coordinates the protocol addresses a unit by. It is
// the encoding the product already persists, so stored refs keep working.
func unitRef(id, name string) ecosystem.UnitRef { return ecosystem.UnitRef(id + ":" + name) }

func splitUnitRef(op string, ref ecosystem.UnitRef) (id, name string, err error) {
	id, name, ok := strings.Cut(string(ref), ":")
	if !ok || strings.TrimSpace(id) == "" || strings.TrimSpace(name) == "" {
		return "", "", ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit ref %q is not addressable by this driver", string(ref))
	}
	return id, name, nil
}

// call sends a JSON body and decodes a JSON response.
func (r *Driver) call(
	ctx context.Context,
	op, method, endpoint string,
	in any,
	out any,
	timeout time.Duration,
) error {
	var raw []byte
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return ecosystem.Wrap(ecosystem.CodeInternal, op, err)
		}
		raw = encoded
	}
	return r.callRaw(ctx, op, method, endpoint, raw, out, timeout)
}

// callRaw is call with a body that is already JSON, for the tool endpoint whose
// arguments arrive opaque.
func (r *Driver) callRaw(
	ctx context.Context,
	op, method, endpoint string,
	raw []byte,
	out any,
	timeout time.Duration,
) error {
	resp, err := r.client.Do(ctx, method, endpoint, raw, timeout)
	if err != nil {
		return transportError(op, err)
	}
	return decodeResponse(op, resp.Status, resp.Body, out)
}

// transportError classifies a call that got no response.
func transportError(op string, err error) error {
	var failure *transport.Failure
	if errors.As(err, &failure) {
		switch failure.Kind {
		case transport.KindRequest:
			return ecosystem.Wrap(ecosystem.CodeInvalid, op, failure)
		case transport.KindTransport, transport.KindRead:
			return ecosystem.Wrap(ecosystem.CodeUnavailable, op, failure)
		}
	}
	return ecosystem.Wrap(ecosystem.CodeInternal, op, err)
}

// decodeResponse turns an error status into its Error and decodes a success
// body into out (when out is non-nil and there is a body).
func decodeResponse(op string, status int, body []byte, out any) error {
	if status >= http.StatusBadRequest {
		return ecosystem.ErrorFromResponse(op, status, body)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return ecosystem.Wrap(ecosystem.CodeInternal, op, fmt.Errorf("decode %s response: %w", op, err))
	}
	return nil
}

// toolRefusal recognises a tool that ran and refused: a 422 whose body is a
// ToolResult with ok=false. A 422 carrying anything else (a node error) is not
// one, and stays an error.
func toolRefusal(status int, body []byte) (ecosystem.ToolResult, bool) {
	if status != http.StatusUnprocessableEntity {
		return ecosystem.ToolResult{}, false
	}
	var res struct {
		OK      *bool  `json:"ok"`
		Content string `json:"content"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &res) != nil || res.OK == nil || *res.OK {
		return ecosystem.ToolResult{}, false
	}
	return ecosystem.ToolResult{OK: false, Content: res.Content, Error: res.Error}, true
}

func (r *Driver) ecosystemURL(id string) string {
	return r.baseURL + "/v1/projects/" + url.PathEscape(id) + "/environments"
}

func (r *Driver) unitURL(id, name string) string {
	return r.ecosystemURL(id) + "/" + url.PathEscape(name)
}
