// Package bridge adapts the legacy in-process pod driver to the ecosystem
// service contract while the two trees coexist during migration.
package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"naokiagents/services/ecosystem"
	"naokiagents/services/ecosystem/internal/pod"
)

const bytesPerMiB = 1024 * 1024

// Bridge keeps the in-process objects that the legacy port cannot recover by
// ref after a process restart.
//
// RunsTools, CopiesPaths, and Maintains are always present because one Bridge
// type serves drivers with four different capability sets. Presence therefore
// cannot vary by driver: Declaration is the only truth, and each optional
// method returns CodeUnsupported unless its capability is declared. Callers
// read that declaration instead of type-asserting, as the contract requires.
type Bridge struct {
	driver pod.Driver
	decl   ecosystem.Declaration
	next   func() string
	stable bool

	mu         sync.Mutex
	ecosystems map[ecosystem.EcosystemRef]*registeredEcosystem
	units      map[ecosystem.UnitRef]registeredUnit
	issued     map[ecosystem.EcosystemRef]struct{}
}

type registeredEcosystem struct {
	ecosystem pod.Ecosystem
	units     []registeredUnit
}

type registeredUnit struct {
	ecosystemRef ecosystem.EcosystemRef
	name         string
	ref          ecosystem.UnitRef
	pod          pod.Pod
	address      ecosystem.Address
}

var (
	_ ecosystem.Ecosystem      = (*Bridge)(nil)
	_ ecosystem.RunsTools      = (*Bridge)(nil)
	_ ecosystem.OpensTerminals = (*Bridge)(nil)
	_ ecosystem.CopiesPaths    = (*Bridge)(nil)
	_ ecosystem.Maintains      = (*Bridge)(nil)
	_ ecosystem.Reaches        = (*Bridge)(nil)
	_ ecosystem.Reconciles     = (*Bridge)(nil)
)

// Option changes construction details without broadening the bridge's public
// runtime contract.
type Option func(*Bridge)

// WithRefs replaces the generator that makes an ecosystem ref unique per
// provision. Tests use it; production does not.
func WithRefs(next func() string) Option {
	return func(b *Bridge) {
		if next != nil {
			b.next = next
		}
	}
}

// WithStableRefs makes the ecosystem ref the sanitized Spec.Name verbatim,
// with no incarnation suffix — and therefore drops CapIncarnationRefs from what
// this bridge reports, because it can no longer make that promise.
//
// It exists because the product addresses ecosystems by a coordinate it derives
// rather than a ref it stored. The environments proxy resolves an upstream with
// ReachableAddr(containerRef, pod.EcosystemID(row.ID), port), taking the
// environment row's database id; library/environments/phases and
// library/sessionworkspace do the same. The docker driver then derives its
// network and container names from that id. So a ref carrying a random suffix
// creates a network nobody looks for afterwards, and the preview proxy stops
// resolving.
//
// This is the capability doing its job rather than being circumvented: a ref
// that is a stable coordinate cannot guarantee that a destroyed ecosystem's old
// refs stop resolving, and saying so is the whole point of declaring it. Making
// the product persist the ref it was given — and stop deriving one — is the
// change that would earn the capability back, and it is a product decision with
// a stored column behind it, not a refactor.
func WithStableRefs() Option {
	return func(b *Bridge) { b.stable = true }
}

// New adapts d to the ecosystem contract, holding it to decl.
//
// Construction rejects a capability whose data the legacy port cannot carry.
// Today that is CapTTL and only CapTTL: pod.Spec has no field for it and
// pod.Ecosystem has no expiry, so a driver declaring it would have its TTL
// dropped in silence — which is the failure this contract exists to remove,
// and construction is the cheapest place to catch it.
func New(d pod.Driver, decl ecosystem.Declaration, opts ...Option) (*Bridge, error) {
	const op = "New"
	if d == nil {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, op, "pod driver is required")
	}
	if strings.TrimSpace(decl.Driver) == "" {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, op, "driver declaration name is required")
	}
	if decl.Supports(ecosystem.CapTTL) {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, op,
			"driver %q declares %q, which this bridge cannot carry: pod.Spec has no TTL field",
			decl.Driver, ecosystem.CapTTL)
	}

	decl.Capabilities = append([]ecosystem.Capability(nil), decl.Capabilities...)
	b := &Bridge{
		driver:     d,
		decl:       decl,
		next:       randomSuffix,
		ecosystems: make(map[ecosystem.EcosystemRef]*registeredEcosystem),
		units:      make(map[ecosystem.UnitRef]registeredUnit),
		issued:     make(map[ecosystem.EcosystemRef]struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	if b.stable {
		// The declaration is corrected rather than rejected: a caller asking for
		// stable refs is describing its addressing, not making a claim, and the
		// honest answer is to stop reporting what the bridge can no longer do.
		b.decl.Capabilities = withoutCapability(b.decl.Capabilities, ecosystem.CapIncarnationRefs)
	}
	return b, nil
}

// withoutCapability returns caps minus drop, leaving order otherwise untouched.
func withoutCapability(caps []ecosystem.Capability, drop ecosystem.Capability) []ecosystem.Capability {
	out := make([]ecosystem.Capability, 0, len(caps))
	for _, c := range caps {
		if c != drop {
			out = append(out, c)
		}
	}
	return out
}

// Provision translates and boots the complete spec, retaining no partial
// registry state when the legacy driver cannot finish it.
//
// The random suffix makes refs name one incarnation rather than a reusable
// ecosystem name. Issued refs are never reused in this process, so after a
// destroy and re-provision the old ref remains CodeNotFound instead of
// reaching the replacement, which makes CapIncarnationRefs truthful.
func (b *Bridge) Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
	const op = "Provision"
	if err := validateSpec(spec); err != nil {
		return ecosystem.Provisioned{}, err
	}
	if err := b.requireSpecCapabilities(spec); err != nil {
		return ecosystem.Provisioned{}, err
	}

	ref, err := b.newRef(spec.Name)
	if err != nil {
		return ecosystem.Provisioned{}, err
	}
	legacy := b.driver.NewEcosystem(pod.EcosystemID(ref))
	if legacy == nil {
		return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver returned a nil ecosystem")
	}

	rollback := func() { _ = legacy.Disconnect() }
	registered := make([]registeredUnit, 0, len(spec.Units))
	seenRefs := make(map[ecosystem.UnitRef]struct{}, len(spec.Units))
	for _, unit := range spec.Units {
		p, bootErr := legacy.Boot(ctx, unit.Name, legacySpec(ref, spec.Labels, unit, b.decl.Supports(ecosystem.CapLabels)))
		if bootErr != nil {
			rollback()
			return ecosystem.Provisioned{}, mapErr(op, bootErr)
		}
		if p == nil {
			rollback()
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver booted a nil unit %q", unit.Name)
		}
		unitRef := ecosystem.UnitRef(p.Ref())
		if unitRef == "" {
			rollback()
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver booted unit %q but cannot name it", unit.Name)
		}
		if _, duplicate := seenRefs[unitRef]; duplicate {
			rollback()
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver reused unit ref %q", unitRef)
		}
		seenRefs[unitRef] = struct{}{}

		address, addressErr := b.address(ctx, ref, unitRef, unit.Ports)
		if addressErr != nil {
			rollback()
			return ecosystem.Provisioned{}, addressErr
		}
		registered = append(registered, registeredUnit{
			ecosystemRef: ref,
			name:         unit.Name,
			ref:          unitRef,
			pod:          p,
			address:      address,
		})
	}

	b.mu.Lock()
	for _, unit := range registered {
		if _, duplicate := b.units[unit.ref]; duplicate {
			b.mu.Unlock()
			rollback()
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver reused unit ref %q", unit.ref)
		}
	}
	record := &registeredEcosystem{ecosystem: legacy, units: registered}
	b.ecosystems[ref] = record
	for _, unit := range registered {
		b.units[unit.ref] = unit
	}
	b.mu.Unlock()

	return provisioned(ref, ecosystem.StatusActive, registered, nil), nil
}

// Inspect reads live unit status while retaining the address established at
// provision time, because the legacy Pod cannot resolve that address itself.
func (b *Bridge) Inspect(_ context.Context, ref ecosystem.EcosystemRef) (ecosystem.Provisioned, error) {
	const op = "Inspect"
	b.mu.Lock()
	record, ok := b.ecosystems[ref]
	if !ok {
		b.mu.Unlock()
		return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeNotFound, op, "ecosystem ref %q is not registered", ref)
	}
	units := append([]registeredUnit(nil), record.units...)
	b.mu.Unlock()

	statuses := make([]ecosystem.Status, len(units))
	anyActive := false
	for i, unit := range units {
		switch status := unit.pod.Status(); status {
		case pod.StatusActive:
			statuses[i] = ecosystem.StatusActive
			anyActive = true
		case pod.StatusDisconnected:
			statuses[i] = ecosystem.StatusDisconnected
		default:
			return ecosystem.Provisioned{}, ecosystem.Errorf(ecosystem.CodeInternal, op, "driver reported unmapped status %q for unit %q", status, unit.ref)
		}
	}
	status := ecosystem.StatusDisconnected
	if anyActive {
		status = ecosystem.StatusActive
	}
	return provisioned(ref, status, units, statuses), nil
}

// Exec uses the Pod rather than the driver's Operator so the legacy object can
// reject execution after it has stopped. A positive command timeout derives a
// child context; an earlier outer deadline still wins.
func (b *Bridge) Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	const op = "Exec"
	if len(cmd.Argv) == 0 {
		return ecosystem.ExecResult{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "command argv is required")
	}
	if cmd.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cmd.Timeout)
		defer cancel()
	}

	// A ref this bridge knows goes through the Pod, because the Pod is the only
	// thing that knows whether it is still active. One it does not know goes to
	// the driver's Operator, which addresses by runtime id and is how the product
	// already execs into a released preview from a later request.
	//
	// This does not guess: an id the driver never issued is rejected by the
	// driver, which is where the knowledge lives. The bridge refusing it first
	// would only mean refusing real refs it has forgotten.
	unit, err := b.resolveUnit(op, ref)
	if err == nil {
		result, execErr := unit.pod.Exec(ctx, cmd.Argv, cmd.WorkDir)
		if execErr != nil {
			return ecosystem.ExecResult{}, mapErr(op, execErr)
		}
		return result, nil
	}

	result, execErr := b.driver.Exec(ctx, string(ref), cmd.Argv, cmd.WorkDir)
	if execErr != nil {
		return ecosystem.ExecResult{}, mapErr(op, execErr)
	}
	return result, nil
}

// Terminal opens a native interactive shell only when the driver declares and
// implements the capability. Unknown-but-valid refs are delegated to the
// operator for the same restart/release reason as Exec.
func (b *Bridge) Terminal(ctx context.Context, ref ecosystem.UnitRef, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	const op = "Terminal"
	if err := b.decl.Require(ecosystem.CapTerminal, op); err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(ref)) == "" {
		return nil, ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit ref is required")
	}
	unit, err := b.resolveUnit(op, ref)
	if err == nil {
		terminals := pod.TerminalsOf(unit.pod)
		if terminals == nil {
			return nil, ecosystem.Errorf(ecosystem.CodeUnsupported, op, "unit %q does not provide terminals", ref)
		}
		session, terminalErr := terminals.Terminal(ctx, opts)
		if terminalErr != nil {
			return nil, mapErr(op, terminalErr)
		}
		return session, nil
	}
	operator, ok := b.driver.(pod.TerminalOperator)
	if !ok {
		return nil, ecosystem.Errorf(ecosystem.CodeUnsupported, op, "driver %q does not provide terminals", b.decl.Driver)
	}
	session, terminalErr := operator.Terminal(ctx, string(ref), opts)
	if terminalErr != nil {
		return nil, mapErr(op, terminalErr)
	}
	return session, nil
}

// Destroy forgets refs before teardown so a failed disconnect cannot leave a
// resolvable handle to a half-dead ecosystem.
//
// A ref this bridge does not know is delegated to the driver rather than
// answered nil, and that is the behaviour the product already depends on. The
// preview path boots an ecosystem, verifies it, and then releases it — the legacy
// port's word for "let go without stopping anything" — and teardown arrives much
// later, in a different request and possibly a different process, calling
// Remove with the environment's own id. For the microVM driver that id IS the
// project and deleting it is exactly right; for docker it is a container id.
// Either way it is what runs today, so the fallback preserves it bit for bit.
//
// It also means the contract needs no release verb. A caller that has stopped
// caring simply stops holding the ref: the service owns the ecosystem, and the
// caller never held anything but a name. And because teardown does eventually
// call Destroy, the registry drains — it is bounded by the ecosystems this
// process still has live, not by every one it ever provisioned.
//
// Not-found is nil, because the contract says destroying what is already gone
// succeeds. A reconciler that has to tell "gone" from "broken" on every sweep
// will eventually get it wrong.
func (b *Bridge) Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error {
	const op = "Destroy"
	b.mu.Lock()
	record, ok := b.ecosystems[ref]
	if !ok {
		b.mu.Unlock()
		if strings.TrimSpace(string(ref)) == "" {
			return nil
		}
		return b.destroyByLabel(ctx, op, ref)
	}
	delete(b.ecosystems, ref)
	for _, unit := range record.units {
		delete(b.units, unit.ref)
	}
	b.mu.Unlock()
	return mapErr(op, record.ecosystem.Disconnect())
}

func (b *Bridge) Renew(_ context.Context, ref ecosystem.EcosystemRef, ttl time.Duration) error {
	const op = "Renew"
	if strings.TrimSpace(string(ref)) == "" {
		return ecosystem.Errorf(ecosystem.CodeInvalid, op, "ecosystem ref is required")
	}
	if ttl <= 0 {
		return ecosystem.Errorf(ecosystem.CodeInvalid, op, "ttl must be positive")
	}
	b.mu.Lock()
	_, ok := b.ecosystems[ref]
	b.mu.Unlock()
	if !ok {
		return ecosystem.Errorf(ecosystem.CodeNotFound, op, "ecosystem ref %q is not registered", ref)
	}
	return nil
}

// destroyByLabel tears down an ecosystem this process is no longer tracking.
//
// Two routes, chosen by what the driver can do rather than by what it is. With
// labels and maintenance, the bridge finds its own units by EcosystemLabel and
// removes each — which is what docker needs, where a ref is a container id and an
// ecosystem id matches nothing. Without them, the ref is delegated whole, which is
// what the remote protocol needs, where the ref IS the project and deleting it is
// the ecosystem.
//
// Not-found is nil on both routes, because the contract's Destroy is idempotent and
// a reconciler must not have to tell "gone" from "broken" on every sweep.
func (b *Bridge) destroyByLabel(ctx context.Context, op string, ref ecosystem.EcosystemRef) error {
	if !b.decl.Supports(ecosystem.CapLabels) || !b.decl.Supports(ecosystem.CapMaintenance) {
		mapped := mapErr(op, b.driver.Remove(ctx, string(ref)))
		if mapped == nil || ecosystem.IsCode(mapped, ecosystem.CodeNotFound) {
			return nil
		}
		return mapped
	}

	listed, err := b.driver.List(ctx, map[string]string{EcosystemLabel: string(ref)})
	if err != nil {
		mapped := mapErr(op, err)
		if ecosystem.IsCode(mapped, ecosystem.CodeNotFound) {
			return nil
		}
		return mapped
	}
	var failed error
	for _, row := range listed {
		removeErr := mapErr(op, b.driver.Remove(ctx, row.ID))
		if removeErr == nil || ecosystem.IsCode(removeErr, ecosystem.CodeNotFound) {
			continue
		}
		failed = errors.Join(failed, removeErr)
	}
	if failed != nil {
		return failed
	}
	// The network outlives the last unit in it, so pruning is part of destroying and
	// not a separate chore somebody has to remember.
	if pruneErr := mapErr(op, b.driver.PruneOrphanNets(ctx)); pruneErr != nil {
		return pruneErr
	}
	return nil
}

// Declaration returns a detached description so callers cannot mutate what
// later capability checks trust.
func (b *Bridge) Declaration() ecosystem.Declaration {
	decl := b.decl
	decl.Capabilities = append([]ecosystem.Capability(nil), b.decl.Capabilities...)
	return decl
}

// RunTool invokes a Pod's optional tools only when the driver declared them.
func (b *Bridge) RunTool(ctx context.Context, ref ecosystem.UnitRef, name string, args []byte) (ecosystem.ToolResult, error) {
	const op = "RunTool"
	if err := b.decl.Require(ecosystem.CapTools, op); err != nil {
		return ecosystem.ToolResult{}, err
	}
	if strings.TrimSpace(name) == "" {
		return ecosystem.ToolResult{}, ecosystem.Errorf(ecosystem.CodeInvalid, op, "tool name is required")
	}
	unit, err := b.resolveUnit(op, ref)
	if err != nil {
		return ecosystem.ToolResult{}, err
	}
	tools := pod.ToolsOf(unit.pod)
	if tools == nil {
		return ecosystem.ToolResult{}, ecosystem.Errorf(ecosystem.CodeUnsupported, op, "unit %q does not provide tools", ref)
	}
	result, err := tools.RunTool(ctx, name, args)
	if err != nil {
		return ecosystem.ToolResult{}, mapErr(op, err)
	}
	return result, nil
}

// CopyPath moves a path only between refs issued by this bridge, preventing a
// stale or foreign handle from reaching the legacy operator.
func (b *Bridge) CopyPath(ctx context.Context, src, dst ecosystem.UnitRef, path string) error {
	const op = "CopyPath"
	if err := b.decl.Require(ecosystem.CapCopyPath, op); err != nil {
		return err
	}
	if _, err := b.resolveUnit(op, src); err != nil {
		return err
	}
	if _, err := b.resolveUnit(op, dst); err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return ecosystem.Errorf(ecosystem.CodeInvalid, op, "path is required")
	}
	return mapErr(op, b.driver.CopyPath(ctx, string(src), string(dst), path))
}

// List exposes legacy discovery only for drivers that declare maintenance.
func (b *Bridge) List(ctx context.Context, selector map[string]string) ([]ecosystem.Listed, error) {
	const op = "List"
	if err := b.decl.Require(ecosystem.CapMaintenance, op); err != nil {
		return nil, err
	}
	rows, err := b.driver.List(ctx, selector)
	if err != nil {
		return nil, mapErr(op, err)
	}
	out := make([]ecosystem.Listed, len(rows))
	for i, row := range rows {
		out[i] = ecosystem.Listed{Ref: ecosystem.UnitRef(row.ID), Labels: row.Labels, CreatedAt: row.CreatedAt}
	}
	return out, nil
}

// Remove delegates even unknown refs because maintenance exists to clean up
// units no live bridge registry owns. Removing an absent unit is idempotent.
func (b *Bridge) Remove(ctx context.Context, ref ecosystem.UnitRef) error {
	const op = "Remove"
	if err := b.decl.Require(ecosystem.CapMaintenance, op); err != nil {
		return err
	}
	err := b.driver.Remove(ctx, string(ref))
	if err == nil || errorsIsPodNotFound(err) {
		return nil
	}
	return mapErr(op, err)
}

// PruneOrphanNets exposes network cleanup only for drivers that declare
// maintenance, keeping the declaration authoritative.
func (b *Bridge) PruneOrphanNets(ctx context.Context) error {
	const op = "PruneOrphanNets"
	if err := b.decl.Require(ecosystem.CapMaintenance, op); err != nil {
		return err
	}
	return mapErr(op, b.driver.PruneOrphanNets(ctx))
}

func validateSpec(spec ecosystem.Spec) error {
	const op = "Provision"
	if len(spec.Units) == 0 {
		return ecosystem.Errorf(ecosystem.CodeInvalid, op, "spec has no units")
	}
	seen := make(map[string]struct{}, len(spec.Units))
	for _, unit := range spec.Units {
		if strings.TrimSpace(unit.Name) == "" {
			return ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit name is required")
		}
		if _, duplicate := seen[unit.Name]; duplicate {
			return ecosystem.Errorf(ecosystem.CodeInvalid, op, "duplicate unit name %q", unit.Name)
		}
		seen[unit.Name] = struct{}{}
		if strings.TrimSpace(unit.Image) == "" {
			return ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit %q image is required", unit.Name)
		}
		if err := unit.Net.Validate(); err != nil {
			return ecosystem.Wrap(ecosystem.CodeInvalid, op, err)
		}
		if unit.Limits.CPUMillis < 0 || unit.Limits.MemoryMiB < 0 || unit.Limits.DiskMiB < 0 {
			return ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit %q has a negative resource limit", unit.Name)
		}
	}
	return nil
}

func (b *Bridge) requireSpecCapabilities(spec ecosystem.Spec) error {
	const op = "Provision"
	if spec.TTL != 0 {
		if err := b.decl.Require(ecosystem.CapTTL, op); err != nil {
			return err
		}
	}
	if len(spec.Labels) > 0 {
		if err := b.decl.Require(ecosystem.CapLabels, op); err != nil {
			return err
		}
	}
	for _, unit := range spec.Units {
		checks := []struct {
			needed bool
			cap    ecosystem.Capability
		}{
			{len(unit.Aliases) > 0, ecosystem.CapAliases},
			{len(unit.Labels) > 0, ecosystem.CapLabels},
			{len(unit.Command) > 0 || strings.TrimSpace(unit.WorkingDir) != "", ecosystem.CapBootCommand},
			{hasHostMount(unit.Mounts), ecosystem.CapHostMounts},
			{hasFixedPort(unit.Ports), ecosystem.CapFixedPublishedPorts},
			{unit.Limits.CPUMillis%1000 != 0, ecosystem.CapFractionalCPU},
			{unit.Limits.DiskMiB != 0, ecosystem.CapDiskLimit},
			{unit.Net == ecosystem.NetNone, ecosystem.CapNoNet},
			{unit.Net == ecosystem.NetBridge, ecosystem.CapBridgeNet},
			{unit.Net == ecosystem.NetHost, ecosystem.CapHostNet},
		}
		for _, check := range checks {
			if check.needed {
				if err := b.decl.Require(check.cap, op); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func hasHostMount(mounts []ecosystem.Mount) bool {
	for _, mount := range mounts {
		if mount.HostPath != "" {
			return true
		}
	}
	return false
}

func hasFixedPort(ports []ecosystem.Port) bool {
	for _, port := range ports {
		if port.PublishedPort != 0 {
			return true
		}
	}
	return false
}

// EcosystemLabel is the label this bridge stamps on every unit it provisions, so
// it can find them again from another process.
//
// It exists because the registry is in-process and the product is not: an
// environment is provisioned in one request and torn down in another, often after a
// restart. Before this, a Destroy of a ref the registry had forgotten could only
// delegate to driver.Remove, which is right for a protocol whose ref IS the project
// and wrong for docker, where a ref is a container id and an ecosystem id matches
// nothing.
//
// The bridge stamps its own key rather than reading the product's
// (naoki.environment_id) on purpose: a bridge that depended on its caller's
// labelling convention would break the day a caller changed it, silently.
const EcosystemLabel = "podbridge.ecosystem"

func legacySpec(ref ecosystem.EcosystemRef, labels map[string]string, unit ecosystem.Unit, stampEcosystem bool) pod.Spec {
	// Each unit gets its own copy: one shared map handed to a driver that
	// stamps its own labels on it would leak them onto the unit's siblings. The
	// unit's own labels go on top, because a unit that names a key means it.
	var unitLabels map[string]string
	if len(labels) > 0 || len(unit.Labels) > 0 || stampEcosystem {
		unitLabels = make(map[string]string, len(labels)+len(unit.Labels)+1)
		for k, v := range labels {
			unitLabels[k] = v
		}
		for k, v := range unit.Labels {
			unitLabels[k] = v
		}
		if stampEcosystem {
			// The bridge's own, last, so a caller cannot shadow it by accident.
			unitLabels[EcosystemLabel] = string(ref)
		}
	}
	mounts := make([]pod.Mount, len(unit.Mounts))
	for i, mount := range unit.Mounts {
		mounts[i] = pod.Mount{HostPath: mount.HostPath, Path: mount.Path, ReadOnly: mount.ReadOnly, Ephemeral: mount.Ephemeral}
	}
	ports := make([]pod.PortMapping, len(unit.Ports))
	for i, port := range unit.Ports {
		ports[i] = pod.PortMapping{HostPort: port.PublishedPort, PodPort: port.Port, Protocol: port.Protocol}
	}
	return pod.Spec{
		Image:       unit.Image,
		Command:     unit.Command,
		Mounts:      mounts,
		Ports:       ports,
		Variables:   unit.Env,
		WorkingDir:  unit.WorkingDir,
		Resources:   pod.Limits{CPUCores: float64(unit.Limits.CPUMillis) / 1000, MemoryBytes: uint64(unit.Limits.MemoryMiB) * bytesPerMiB, DiskSizeBytes: uint64(unit.Limits.DiskMiB) * bytesPerMiB},
		NetMode:     pod.NetMode(unit.Net),
		Labels:      unitLabels,
		Aliases:     unit.Aliases,
		EcosystemID: pod.EcosystemID(ref),
	}
}

// address resolves where a unit answers, one declared port at a time.
//
// ReachableAddr is all the legacy port offers here, and it answers a narrower
// question than Address asks: one "host:port" reachable from the calling
// process, which on a driver that publishes ports is the published address and
// on one that does not is the in-ecosystem address. So Host is that host, and
// PublishedHost and Endpoint stay empty because pod.Pod carries neither.
//
// The published port comes from the same answer only when the driver declares
// CapPublishedPorts. Without that declaration the contract says published
// equals declared, and the bridge says exactly that rather than reporting a
// number no driver promised to keep.
// Exists answers the reconciler's question through the legacy port's own
// ExistenceReader, which is exactly the shape of it: a stored id, a bool, and an
// error that means "could not tell".
//
// Only a driver that declares CapExistenceCheck is asked. The gate is not a
// formality: the two drivers that implement ExistenceReader ask a node or a cloud
// API, and the two that do not keep their state in this process. A bridge over one
// of those would answer "gone" for every ecosystem the moment the service
// restarts, and the caller on the other side of this method is the reconciler that
// tears down what it believes is gone.
func (b *Bridge) Exists(ctx context.Context, ref ecosystem.EcosystemRef) (bool, error) {
	const op = "Exists"
	id := strings.TrimSpace(string(ref))
	if id == "" {
		return false, ecosystem.Errorf(ecosystem.CodeInvalid, op, "ecosystem ref is required")
	}
	if !b.decl.Supports(ecosystem.CapExistenceCheck) {
		return false, ecosystem.Errorf(ecosystem.CodeUnsupported, op,
			"driver %q does not declare %s", b.decl.Driver, ecosystem.CapExistenceCheck)
	}
	reader, ok := b.driver.(pod.ExistenceReader)
	if !ok {
		return false, ecosystem.Errorf(ecosystem.CodeInternal, op,
			"driver %q declares %s but does not implement it", b.decl.Driver, ecosystem.CapExistenceCheck)
	}
	got, err := reader.Exists(ctx, id)
	if err != nil {
		return false, mapErr(op, err)
	}
	return got, nil
}

// DialAddress asks the driver where one unit's port answers, which is the one
// question the legacy port's ReachableAddr answers and the only reason a caller
// that already holds a ref would still need the driver.
//
// It resolves live rather than reading back what Provision recorded, and that is
// deliberate: the recorded address was true when the unit came up, and the caller
// asking this is usually a request-scoped path — a proxy — that must not send a
// user to a port the driver has since re-published. Where the driver's answer
// cannot change, the driver is free to answer from its own state; that is its
// decision to make, not this bridge's.
//
// A unit this bridge does not know still resolves through the driver: the ref is
// the driver's own id, and a registry miss means this process restarted, not that
// the unit is gone. That is the same fallback Exec and Destroy make.
func (b *Bridge) DialAddress(ctx context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error) {
	const op = "DialAddress"
	if strings.TrimSpace(string(ref)) == "" {
		return "", ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit ref is required")
	}
	if unitPort == 0 {
		return "", ecosystem.Errorf(ecosystem.CodeInvalid, op, "unit port is required")
	}
	if !b.decl.Supports(ecosystem.CapDialAddress) {
		return "", ecosystem.Errorf(ecosystem.CodeUnsupported, op,
			"driver %q does not declare %s", b.decl.Driver, ecosystem.CapDialAddress)
	}

	// The ecosystem ref is what docker derives its network name from, so a unit
	// whose ecosystem this bridge knows must pass it. When it does not, the empty
	// id is what the legacy port already accepts: docker only needs it for the
	// in-network fallback, and the other three ignore it.
	var ecosystemRef ecosystem.EcosystemRef
	if unit, err := b.resolveUnit(op, ref); err == nil {
		ecosystemRef = unit.ecosystemRef
	}

	addr, err := b.driver.ReachableAddr(ctx, string(ref), pod.EcosystemID(ecosystemRef), int(unitPort))
	if err != nil {
		return "", mapErr(op, err)
	}
	host, _ := splitAddr(addr)
	if host == "" {
		return "", ecosystem.Errorf(ecosystem.CodeInternal, op,
			"driver reported %q as the address of unit %q, which names no host", addr, ref)
	}
	return strings.TrimSpace(addr), nil
}

func (b *Bridge) address(ctx context.Context, ecosystemRef ecosystem.EcosystemRef, unitRef ecosystem.UnitRef, ports []ecosystem.Port) (ecosystem.Address, error) {
	const op = "Provision"
	if len(ports) == 0 {
		return ecosystem.Address{}, nil
	}
	reportPublished := b.decl.Supports(ecosystem.CapPublishedPorts)

	var host string
	bindings := make([]ecosystem.PortBinding, len(ports))
	for i, port := range ports {
		addr, err := b.driver.ReachableAddr(ctx, string(unitRef), pod.EcosystemID(ecosystemRef), int(port.Port))
		if err != nil {
			cause := fmt.Errorf("driver booted unit %q but cannot report where port %d answers: %w", unitRef, port.Port, err)
			return ecosystem.Address{}, ecosystem.Wrap(ecosystem.CodeInternal, op, cause)
		}
		gotHost, gotPort := splitAddr(addr)
		if gotHost == "" {
			return ecosystem.Address{}, ecosystem.Errorf(ecosystem.CodeInternal, op,
				"driver reported %q as the address of unit %q, which names no host", addr, unitRef)
		}
		if host == "" {
			host = gotHost
		}

		protocol := port.Protocol
		if protocol == "" {
			protocol = "tcp"
		}
		published := port.Port
		if port.PublishedPort != 0 {
			published = port.PublishedPort
		}
		if reportPublished && gotPort != 0 {
			published = gotPort
		}
		bindings[i] = ecosystem.PortBinding{UnitPort: port.Port, PublishedPort: published, Protocol: protocol}
	}
	return ecosystem.Address{Host: host, Ports: bindings}, nil
}

// splitAddr pulls a host and a port out of what ReachableAddr returned. Every
// driver formats it as "host:port", but a bare host is accepted rather than
// refused: the host is the part a caller cannot do without, and losing the
// address entirely over a missing colon would be the worse answer.
func splitAddr(addr string) (string, uint16) {
	addr = strings.TrimSpace(addr)
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, 0
	}
	number, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return host, 0
	}
	return host, uint16(number)
}

func provisioned(ref ecosystem.EcosystemRef, status ecosystem.Status, units []registeredUnit, statuses []ecosystem.Status) ecosystem.Provisioned {
	out := ecosystem.Provisioned{Ref: ref, Status: status, Units: make([]ecosystem.ProvisionedUnit, len(units))}
	for i, unit := range units {
		unitStatus := ecosystem.StatusActive
		if statuses != nil {
			unitStatus = statuses[i]
		}
		out.Units[i] = ecosystem.ProvisionedUnit{Name: unit.name, Ref: unit.ref, Status: unitStatus, Address: unit.address}
		out.Units[i].Address.Ports = append([]ecosystem.PortBinding(nil), unit.address.Ports...)
	}
	return out
}

func (b *Bridge) resolveUnit(op string, ref ecosystem.UnitRef) (registeredUnit, error) {
	b.mu.Lock()
	unit, ok := b.units[ref]
	b.mu.Unlock()
	if !ok {
		return registeredUnit{}, ecosystem.Errorf(ecosystem.CodeNotFound, op, "unit ref %q is not registered", ref)
	}
	return unit, nil
}

func (b *Bridge) newRef(name string) (ecosystem.EcosystemRef, error) {
	const op = "Provision"
	prefix := sanitize(name)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stable {
		name = strings.TrimSpace(name)
		if name == "" {
			return "", ecosystem.Errorf(ecosystem.CodeInvalid, op,
				"stable refs need a Spec.Name: without one every ecosystem would answer to the same ref")
		}
		// Verbatim, not sanitized. The whole point of a stable ref is that it equals
		// the coordinate the rest of the product already uses: teardown calls Remove
		// with the environment row's id exactly as stored, and the legacy path hands
		// that same string to the driver untouched. Sanitizing here would silently
		// produce a ref that matches for a lowercase id and diverges for anything
		// else, which is the worst of both — it would look correct in every test
		// written against a UUID. Making a name safe for a network or a container is
		// the driver's job, and the drivers already do it.
		ref := ecosystem.EcosystemRef(name)
		if _, live := b.ecosystems[ref]; live {
			return "", ecosystem.Errorf(ecosystem.CodeInvalid, op,
				"ecosystem %q is already provisioned; destroy it before provisioning it again", ref)
		}
		b.issued[ref] = struct{}{}
		return ref, nil
	}
	for range 16 {
		suffix := b.next()
		if suffix == "" {
			return "", ecosystem.Errorf(ecosystem.CodeInternal, op, "ecosystem ref generator returned an empty suffix")
		}
		ref := ecosystem.EcosystemRef(prefix + "-" + suffix)
		if _, exists := b.issued[ref]; exists {
			continue
		}
		b.issued[ref] = struct{}{}
		return ref, nil
	}
	return "", ecosystem.Errorf(ecosystem.CodeInternal, op, "ecosystem ref generator could not produce a unique ref")
}

func randomSuffix() string {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(raw[:])
}

func sanitize(name string) string {
	if name == "" {
		return "eco"
	}
	var out strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
		} else {
			out.WriteByte('-')
		}
	}
	return out.String()
}

func errorsIsPodNotFound(err error) bool {
	return errors.Is(err, pod.ErrPodNotFound)
}
