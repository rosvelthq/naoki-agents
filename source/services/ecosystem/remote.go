package ecosystem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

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

// HTTPDoer is the one thing Remote needs from an HTTP client. Taking the
// interface rather than *http.Client keeps this package free of transport
// policy and lets a test serve the protocol without a socket.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Remote is the driver that speaks the nknode HTTP protocol. It is what the
// control plane uses once nknode runs out of process, and it is the reference
// reader of the wire types: anything it cannot express, the protocol cannot
// express.
type Remote struct {
	baseURL          string
	doer             HTTPDoer
	provisionTimeout time.Duration
}

var (
	_ Ecosystem = (*Remote)(nil)
	_ RunsTools = (*Remote)(nil)
)

// RemoteOption configures a Remote.
type RemoteOption func(*Remote)

// WithHTTPDoer replaces the default client. Give it one with a timeout.
func WithHTTPDoer(d HTTPDoer) RemoteOption {
	return func(r *Remote) {
		if d != nil {
			r.doer = d
		}
	}
}

// WithProvisionTimeout bounds Provision, which boots machines and takes far
// longer than every other call. Zero leaves it to the context alone.
func WithProvisionTimeout(d time.Duration) RemoteOption {
	return func(r *Remote) { r.provisionTimeout = d }
}

// NewRemote builds a driver against the nknode at baseURL, which must be an
// absolute http or https URL with no path.
func NewRemote(baseURL string, opts ...RemoteOption) (*Remote, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, Errorf(CodeInvalid, "NewRemote", "base url is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, Wrap(CodeInvalid, "NewRemote", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, Errorf(CodeInvalid, "NewRemote", "base url scheme %q is not http or https", parsed.Scheme)
	}
	if parsed.Host == "" {
		return nil, Errorf(CodeInvalid, "NewRemote", "base url %q has no host", baseURL)
	}
	r := &Remote{
		baseURL:          trimmed,
		doer:             &http.Client{Timeout: 30 * time.Second},
		provisionTimeout: 10 * time.Minute,
	}
	for _, opt := range opts {
		opt(r)
	}
	return r, nil
}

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
//   - no CapIncarnationRefs: see the capability's own comment.
var remoteDeclaration = Declaration{
	Driver: "remote",
	Capabilities: []Capability{
		CapTTL,
		CapBridgeNet,
		CapPublishedPorts,
		CapDiskLimit,
		CapTools,
	},
}

// Declaration reports what this driver honours.
func (r *Remote) Declaration() Declaration { return remoteDeclaration }

// Provision brings up every unit in spec under spec.Name.
//
// The protocol answers a failed provision with HTTP 202 and a body whose
// status says "failed", so success here is decided by the body, never by the
// status line. On that failure the node has already rolled back what this call
// added, but the ecosystem may predate the call, so the returned Provisioned
// still carries the ref: the caller can Inspect or Destroy it.
func (r *Remote) Provision(ctx context.Context, spec Spec) (Provisioned, error) {
	const op = "Provision"

	body, err := r.provisionRequest(spec)
	if err != nil {
		return Provisioned{}, err
	}

	var out WireEcosystem
	ref := Provisioned{Ref: EcosystemRef(spec.Name)}
	callErr := r.call(ctx, op, http.MethodPost, r.ecosystemURL(spec.Name), body, &out, r.provisionTimeout)
	if callErr != nil {
		return ref, callErr
	}
	return r.readEcosystem(op, spec.Name, out)
}

// Inspect reads an ecosystem back. A gone ecosystem is CodeNotFound.
func (r *Remote) Inspect(ctx context.Context, ref EcosystemRef) (Provisioned, error) {
	const op = "Inspect"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return Provisioned{}, Errorf(CodeInvalid, op, "ecosystem ref is required")
	}
	var out WireEcosystem
	if err := r.call(ctx, op, http.MethodGet, r.ecosystemURL(id), nil, &out, 0); err != nil {
		return Provisioned{}, err
	}
	return r.readEcosystem(op, id, out)
}

// Destroy releases the ecosystem. Destroying what is already gone returns nil.
func (r *Remote) Destroy(ctx context.Context, ref EcosystemRef) error {
	const op = "Destroy"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return Errorf(CodeInvalid, op, "ecosystem ref is required")
	}
	err := r.call(ctx, op, http.MethodDelete, r.ecosystemURL(id), nil, nil, 0)
	if IsCode(err, CodeNotFound) {
		return nil
	}
	return err
}

// Exec runs a command in one unit and waits for it.
func (r *Remote) Exec(ctx context.Context, ref UnitRef, cmd Command) (ExecResult, error) {
	const op = "Exec"
	id, name, err := splitUnitRef(op, ref)
	if err != nil {
		return ExecResult{}, err
	}
	if len(cmd.Argv) == 0 {
		return ExecResult{}, Errorf(CodeInvalid, op, "command argv is required")
	}
	seconds, err := execSeconds(ctx, op, cmd.Timeout)
	if err != nil {
		return ExecResult{}, err
	}

	body := WireExecRequest{Argv: cmd.Argv, WorkDir: cmd.WorkDir, TimeoutSeconds: seconds}
	var out WireExecResult
	endpoint := r.unitURL(id, name) + "/exec"
	if err := r.call(ctx, op, http.MethodPost, endpoint, body, &out, time.Duration(seconds)*time.Second); err != nil {
		return ExecResult{}, err
	}
	if msg := strings.TrimSpace(out.Error); msg != "" {
		return ExecResult{}, codedError(op, out.Code, msg)
	}
	return ExecResult{ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}, nil
}

// RunTool calls one of the unit's tools. A tool the unit does not have is
// CodeUnsupported, which is the code ErrToolUnsupported maps to.
func (r *Remote) RunTool(ctx context.Context, ref UnitRef, name string, args []byte) (ToolResult, error) {
	const op = "RunTool"
	id, unit, err := splitUnitRef(op, ref)
	if err != nil {
		return ToolResult{}, err
	}
	tool := strings.TrimSpace(name)
	if tool == "" {
		return ToolResult{}, Errorf(CodeInvalid, op, "tool name is required")
	}
	if len(args) == 0 {
		args = []byte(`{}`)
	}

	var out ToolResult
	endpoint := r.unitURL(id, unit) + "/tools/" + url.PathEscape(tool)
	err = r.callRaw(ctx, op, http.MethodPost, endpoint, args, &out, 0)
	if err != nil {
		// A node that predates the code field answers 404 for all three of
		// "no such tool", "no such unit" and "no such ecosystem". Collapsing
		// them into CodeUnsupported is what the old client did, and it reads a
		// destroyed ecosystem as a missing feature. Honour the code when the
		// node sends one; fall back to the old collapse only when it does not,
		// because then there is genuinely nothing to tell them apart with.
		if CodeOf(err) == CodeNotFound && statusOnlyCode(err) {
			return ToolResult{}, Errorf(CodeUnsupported, op, "unit %q has no tool %q", unit, tool)
		}
		return ToolResult{}, err
	}
	return out, nil
}

// provisionRequest translates a Spec, refusing everything this protocol cannot
// carry instead of dropping it.
func (r *Remote) provisionRequest(spec Spec) (WireProvisionRequest, error) {
	const op = "Provision"
	if strings.TrimSpace(spec.Name) == "" {
		return WireProvisionRequest{}, Errorf(CodeInvalid, op,
			"spec name is required: it is the ecosystem's identity on the wire")
	}
	if len(spec.Units) == 0 {
		return WireProvisionRequest{}, Errorf(CodeInvalid, op, "spec has no units")
	}
	if len(spec.Labels) > 0 {
		if err := remoteDeclaration.Require(CapLabels, op); err != nil {
			return WireProvisionRequest{}, err
		}
	}
	minutes, err := ttlMinutes(op, spec.TTL)
	if err != nil {
		return WireProvisionRequest{}, err
	}

	seen := make(map[string]struct{}, len(spec.Units))
	units := make([]WireUnitSpec, 0, len(spec.Units))
	for _, unit := range spec.Units {
		name := strings.TrimSpace(unit.Name)
		if name == "" {
			return WireProvisionRequest{}, Errorf(CodeInvalid, op, "unit name is required")
		}
		if _, dup := seen[name]; dup {
			return WireProvisionRequest{}, Errorf(CodeInvalid, op, "duplicate unit name %q", name)
		}
		seen[name] = struct{}{}
		wired, err := r.unitSpec(op, unit)
		if err != nil {
			return WireProvisionRequest{}, err
		}
		units = append(units, wired)
	}
	return WireProvisionRequest{Units: units, TTLMinutes: minutes}, nil
}

func (r *Remote) unitSpec(op string, unit Unit) (WireUnitSpec, error) {
	if strings.TrimSpace(unit.Image) == "" {
		return WireUnitSpec{}, Errorf(CodeInvalid, op, "unit %q has no image", unit.Name)
	}
	if err := unit.Net.Validate(); err != nil {
		return WireUnitSpec{}, err
	}
	switch unit.Net {
	case NetBridge:
	case NetNone:
		if err := remoteDeclaration.Require(CapNoNet, op); err != nil {
			return WireUnitSpec{}, err
		}
	case NetHost:
		if err := remoteDeclaration.Require(CapHostNet, op); err != nil {
			return WireUnitSpec{}, err
		}
	}
	if len(unit.Aliases) > 0 {
		if err := remoteDeclaration.Require(CapAliases, op); err != nil {
			return WireUnitSpec{}, err
		}
	}

	ports := make([]WirePort, 0, len(unit.Ports))
	for _, p := range unit.Ports {
		if p.Port == 0 {
			return WireUnitSpec{}, Errorf(CodeInvalid, op, "unit %q declares port 0", unit.Name)
		}
		if p.PublishedPort != 0 {
			if err := remoteDeclaration.Require(CapFixedPublishedPorts, op); err != nil {
				return WireUnitSpec{}, err
			}
		}
		ports = append(ports, WirePort{Port: int(p.Port), Protocol: p.Protocol})
	}

	mounts := make([]WireMount, 0, len(unit.Mounts))
	for _, m := range unit.Mounts {
		if strings.TrimSpace(m.HostPath) != "" {
			if err := remoteDeclaration.Require(CapHostMounts, op); err != nil {
				return WireUnitSpec{}, err
			}
		}
		if strings.TrimSpace(m.Path) == "" {
			return WireUnitSpec{}, Errorf(CodeInvalid, op, "unit %q has a mount with no path", unit.Name)
		}
		mounts = append(mounts, WireMount{Path: m.Path, Ephemeral: m.Ephemeral, ReadOnly: m.ReadOnly})
	}

	cpu, memory, disk, err := limits(op, unit)
	if err != nil {
		return WireUnitSpec{}, err
	}

	out := WireUnitSpec{
		Name:         strings.TrimSpace(unit.Name),
		Image:        unit.Image,
		Ports:        ports,
		CPU:          cpu,
		Memory:       memory,
		Env:          unit.Env,
		Command:      unit.Command,
		WorkingDir:   unit.WorkingDir,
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
func limits(op string, unit Unit) (cpu, memory, disk int, err error) {
	l := unit.Limits
	if l.CPUCores < 0 {
		return 0, 0, 0, Errorf(CodeInvalid, op, "unit %q has negative cpu", unit.Name)
	}
	if l.CPUCores != 0 {
		if l.CPUCores != math.Trunc(l.CPUCores) {
			// Not CodeInvalid: docker serves this spec exactly. What is missing
			// is a capability, and saying so tells the caller another driver
			// would do it.
			if err := remoteDeclaration.Require(CapFractionalCPU, op); err != nil {
				return 0, 0, 0, Errorf(CodeUnsupported, op,
					"unit %q asks for %g cores: this driver's number is a count of virtual CPUs, "+
						"so a fraction has no meaning and it will not round",
					unit.Name, l.CPUCores)
			}
		}
		cpu = int(l.CPUCores)
	}
	if l.MemoryBytes != 0 {
		if l.MemoryBytes%mib != 0 {
			return 0, 0, 0, Errorf(CodeInvalid, op,
				"unit %q asks for %d bytes of memory: this driver carries whole MiB and will not round",
				unit.Name, l.MemoryBytes)
		}
		if l.MemoryBytes > math.MaxInt {
			return 0, 0, 0, Errorf(CodeInvalid, op,
				"unit %q asks for %d bytes of memory, more than an int can carry",
				unit.Name, l.MemoryBytes)
		}
		memory = int(l.MemoryBytes)
	}
	if l.DiskSizeBytes != 0 {
		if l.DiskSizeBytes%mib != 0 {
			return 0, 0, 0, Errorf(CodeInvalid, op,
				"unit %q asks for %d bytes of disk: this driver carries whole MiB and will not round",
				unit.Name, l.DiskSizeBytes)
		}
		mibs := l.DiskSizeBytes / mib
		if mibs > math.MaxInt {
			return 0, 0, 0, Errorf(CodeInvalid, op,
				"unit %q asks for %d bytes of disk, more than an int can carry",
				unit.Name, l.DiskSizeBytes)
		}
		disk = int(mibs)
	}
	return cpu, memory, disk, nil
}

// ttlMinutes converts a TTL, refusing anything the protocol cannot say exactly.
func ttlMinutes(op string, ttl time.Duration) (int, error) {
	switch {
	case ttl == 0:
		return 0, nil
	case ttl < 0:
		return 0, Errorf(CodeInvalid, op, "negative ttl %s", ttl)
	case ttl%time.Minute != 0:
		return 0, Errorf(CodeInvalid, op,
			"ttl %s is not whole minutes: this driver carries whole minutes and will not round", ttl)
	}
	minutes := int(ttl / time.Minute)
	if minutes > remoteMaxTTLMinutes {
		return 0, Errorf(CodeInvalid, op, "ttl %s exceeds the protocol's ceiling of %d minutes",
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
		return 0, Errorf(CodeInvalid, op, "negative timeout %s", timeout)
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
		return 0, Wrap(CodeUnavailable, op, context.DeadlineExceeded)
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
func (r *Remote) readEcosystem(op, id string, w WireEcosystem) (Provisioned, error) {
	out := Provisioned{Ref: EcosystemRef(id), Status: StatusActive}
	if w.Status != WireStatusRunning {
		msg := strings.TrimSpace(w.Error)
		if msg == "" {
			msg = fmt.Sprintf("ecosystem %q reported status %q", id, w.Status)
		}
		return out, codedError(op, w.Code, msg)
	}
	units := make([]ProvisionedUnit, 0, len(w.Units))
	for _, u := range w.Units {
		if u.Status != WireStatusRunning {
			msg := strings.TrimSpace(u.Error)
			if msg == "" {
				msg = fmt.Sprintf("unit %q reported status %q", u.Name, u.Status)
			}
			return out, codedError(op, u.Code, msg)
		}
		units = append(units, ProvisionedUnit{
			Name:    u.Name,
			Ref:     unitRef(id, u.Name),
			Status:  StatusActive,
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
func address(u WireUnit) Address {
	inside := u.ContainerPorts
	if len(inside) == 0 {
		inside = u.Ports
	}
	bindings := make([]PortBinding, 0, len(inside))
	for i, p := range inside {
		if p <= 0 || p > math.MaxUint16 {
			continue
		}
		b := PortBinding{UnitPort: uint16(p), Protocol: "tcp"}
		// PublishedPorts is index-parallel to the ports inside the unit.
		if i < len(u.PublishedPorts) && u.PublishedPorts[i] > 0 && u.PublishedPorts[i] <= math.MaxUint16 {
			b.PublishedPort = uint16(u.PublishedPorts[i])
		}
		bindings = append(bindings, b)
	}
	addr := Address{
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
func codedError(op string, code Code, message string) *Error {
	return WireError{Code: code, Message: message}.Err(op)
}

func (r *Remote) ecosystemURL(id string) string {
	return r.baseURL + "/v1/projects/" + url.PathEscape(id) + "/environments"
}

func (r *Remote) unitURL(id, name string) string {
	return r.ecosystemURL(id) + "/" + url.PathEscape(name)
}

// unitRef encodes the two coordinates the protocol addresses a unit by. It is
// the encoding the product already persists, so stored refs keep working.
func unitRef(id, name string) UnitRef { return UnitRef(id + ":" + name) }

func splitUnitRef(op string, ref UnitRef) (id, name string, err error) {
	id, name, ok := strings.Cut(string(ref), ":")
	if !ok || strings.TrimSpace(id) == "" || strings.TrimSpace(name) == "" {
		return "", "", Errorf(CodeInvalid, op, "unit ref %q is not addressable by this driver", string(ref))
	}
	return id, name, nil
}

// call sends a JSON body and decodes a JSON response.
func (r *Remote) call(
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
			return Wrap(CodeInternal, op, err)
		}
		raw = encoded
	}
	return r.callRaw(ctx, op, method, endpoint, raw, out, timeout)
}

// callRaw is call with a body that is already JSON, for the tool endpoint whose
// arguments arrive opaque.
func (r *Remote) callRaw(
	ctx context.Context,
	op, method, endpoint string,
	raw []byte,
	out any,
	timeout time.Duration,
) error {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	var body io.Reader
	if raw != nil {
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return Wrap(CodeInvalid, op, err)
	}
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := r.doer.Do(req)
	if err != nil {
		// A transport failure says nothing about whether the request landed,
		// which is exactly what CodeUnavailable means. The cause is kept so
		// errors.Is still sees a cancelled or expired context.
		return Wrap(CodeUnavailable, op, err)
	}
	defer func() { _ = resp.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return Wrap(CodeUnavailable, op, err)
	}
	if resp.StatusCode >= 400 {
		return statusError(op, resp.StatusCode, payload)
	}
	if out == nil || len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return Wrap(CodeInternal, op, fmt.Errorf("decode %s response: %w", op, err))
	}
	return nil
}

// statusOnlyCode reports whether err's code was inferred from the HTTP status
// because the body carried none. It is how a driver can tell "this node told me
// what went wrong" from "I guessed from a 404".
func statusOnlyCode(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.fromStatus
}

// statusError builds the error a non-2xx response describes. The body's code
// wins when it has one; the status line is the fallback for a node that
// predates the field, or for a proxy answering in its place.
func statusError(op string, status int, payload []byte) *Error {
	var wire WireError
	if err := json.Unmarshal(payload, &wire); err != nil {
		wire = WireError{}
	}
	inferred := false
	if wire.Code == "" {
		wire.Code = CodeForStatus(status)
		inferred = true
	}
	if strings.TrimSpace(wire.Message) == "" {
		wire.Message = strings.TrimSpace(string(payload))
	}
	if wire.Message == "" {
		wire.Message = http.StatusText(status)
	}
	out := wire.Err(op)
	out.fromStatus = inferred
	return out
}
