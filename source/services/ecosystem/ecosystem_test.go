package ecosystem

import (
	"errors"
	"testing"
)

func TestIsCode_SurvivesWrapping(t *testing.T) {
	t.Parallel()
	cause := errors.New("dial tcp: connection refused")
	err := Wrap(CodeUnavailable, "Provision", cause)

	if !IsCode(err, CodeUnavailable) {
		t.Errorf("IsCode(CodeUnavailable) = false, want true")
	}
	if IsCode(err, CodeNotFound) {
		t.Errorf("IsCode(CodeNotFound) = true, want false")
	}
	if !errors.Is(err, cause) {
		t.Errorf("the local cause must stay reachable through errors.Is")
	}
	if got := CodeOf(err); got != CodeUnavailable {
		t.Errorf("CodeOf = %q, want %q", got, CodeUnavailable)
	}
	if got := CodeOf(cause); got != "" {
		t.Errorf("CodeOf(plain error) = %q, want empty", got)
	}
}

func TestWireError_UnknownCodeIsNotSupported(t *testing.T) {
	t.Parallel()
	// A caller must never read a typo, an old driver, or a truncated body as
	// "this worked" or as a code it knows.
	for _, raw := range []Code{"", "unsupported", "UNSUPORTED", "TEAPOT", "CONFLIT"} {
		err := WireError{Code: raw, Message: "x"}.Err("Exec")
		if err.Code != CodeInternal {
			t.Errorf("WireError{Code: %q}.Err() = %q, want %q", raw, err.Code, CodeInternal)
		}
		if IsCode(err, CodeUnsupported) || IsCode(err, CodeConflict) {
			t.Errorf("WireError{Code: %q} must not read as a code we know", raw)
		}
		if err.Op != "Exec" {
			t.Errorf("Err(op) must label the error with the caller's operation, got %q", err.Op)
		}
	}
}

func TestWireError_RoundTripKeepsTheCode(t *testing.T) {
	t.Parallel()
	// This is the guarantee the whole package exists for: the code has to mean
	// the same thing on the far side of the network.
	for _, code := range []Code{CodeUnauthenticated, CodeUnsupported, CodeConflict, CodeNotFound, CodeExhausted} {
		original := Errorf(code, "Provision", "driver %q cannot do %q", "remote", CapBridgeNet)
		crossed := original.Wire().Err("Provision")

		if !IsCode(crossed, code) {
			t.Fatalf("%s did not survive the round trip: %v", code, crossed)
		}
		if crossed.Message != original.Message {
			t.Errorf("round trip changed the message: %q, want %q", crossed.Message, original.Message)
		}
		if crossed.Cause != nil {
			t.Errorf("the local cause must not cross the network, got %v", crossed.Cause)
		}
	}
}

func TestDeclaration_RequireAnswersUnsupported(t *testing.T) {
	t.Parallel()
	d := Declaration{Driver: "remote", Capabilities: []Capability{CapTTL, CapTools}}

	if !d.Supports(CapTTL) || !d.Supports(CapTools) {
		t.Errorf("Supports missed a declared capability: %+v", d)
	}
	if d.Supports(CapBridgeNet) {
		t.Errorf("Supports(CapBridgeNet) = true on a driver that never declared it")
	}
	if err := d.Require(CapTTL, "Provision"); err != nil {
		t.Errorf("Require on a declared capability returned %v, want nil", err)
	}
	err := d.Require(CapHostMounts, "Provision")
	if !IsCode(err, CodeUnsupported) {
		t.Fatalf("Require on a missing capability = %v, want CodeUnsupported", err)
	}
}

func TestNetMode_ValidateIsInvalidNotInternal(t *testing.T) {
	t.Parallel()
	for _, ok := range []NetMode{NetNone, NetBridge, NetHost} {
		if err := ok.Validate(); err != nil {
			t.Errorf("%q.Validate() = %v, want nil", ok, err)
		}
	}
	err := NetMode("brigde").Validate()
	if !IsCode(err, CodeInvalid) {
		t.Errorf("a typo in a net mode must be INVALID, got %v", err)
	}
}

func TestProvisioned_UnitLookup(t *testing.T) {
	t.Parallel()
	p := Provisioned{
		Ref:    "eco-1",
		Status: StatusActive,
		Units: []ProvisionedUnit{
			{Name: "api", Ref: "u-1", Status: StatusActive},
			{Name: "db", Ref: "u-2", Status: StatusDisconnected},
		},
	}
	if u, ok := p.Unit("db"); !ok || u.Ref != "u-2" || u.Status != StatusDisconnected {
		t.Errorf("Unit(db) = %+v, %v", u, ok)
	}
	if _, ok := p.Unit("worker"); ok {
		t.Errorf("Unit(worker) found something that was never provisioned")
	}
}

func TestCapabilities_AreDistinctStrings(t *testing.T) {
	t.Parallel()
	// Every capability names a field or an operation that exists on one side
	// of the contract and not the other. A duplicated value would make two of
	// them indistinguishable in a Declaration, and the conformance suite would
	// silently test one twice.
	all := []Capability{
		CapNoNet, CapTTL, CapBridgeNet, CapHostNet, CapAliases, CapHostMounts,
		CapPublishedPorts, CapFixedPublishedPorts, CapLabels, CapDiskLimit,
		CapTools, CapTerminal, CapCopyPath, CapMaintenance,
	}
	seen := map[Capability]bool{}
	for _, c := range all {
		if c == "" {
			t.Errorf("a capability has an empty value")
		}
		if seen[c] {
			t.Errorf("duplicate capability value %q", c)
		}
		seen[c] = true
	}

	// A driver that declares nothing supports nothing — including the network
	// modes. NetNone is not free: the microvm provider refuses everything but
	// bridge.
	var none Declaration
	for _, c := range all {
		if none.Supports(c) {
			t.Errorf("an empty Declaration claims %q", c)
		}
	}
}
