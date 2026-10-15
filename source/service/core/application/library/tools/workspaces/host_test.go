package workspaces

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/unit"
	"naokiagents/services/ecosystem"
)

// fakeSvc is the Ecosystems service as the host sees it.
type fakeSvc struct {
	decl      ecosystem.Declaration
	execRefs  []ecosystem.UnitRef
	execRes   ecosystem.ExecResult
	toolRefs  []ecosystem.UnitRef
	toolNames []string
	toolRes   ecosystem.ToolResult
	toolErr   error
}

func (f *fakeSvc) Exec(_ context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	f.execRefs = append(f.execRefs, ref)
	return f.execRes, nil
}

func (f *fakeSvc) Declaration() ecosystem.Declaration { return f.decl }

// withTools is a service that also runs tools. It is a separate type on purpose:
// the host must decide by declaration and not by what happens to be implemented.
type withTools struct{ *fakeSvc }

// The signature has to match ecosystem.RunsTools exactly — []byte, not
// json.RawMessage. They share an underlying type and Go still treats them as
// different methods, so the first draft of this fake silently did not implement
// the interface and the host correctly answered "no tools".
func (w withTools) RunTool(_ context.Context, ref ecosystem.UnitRef, name string, _ []byte) (ecosystem.ToolResult, error) {
	w.toolRefs = append(w.toolRefs, ref)
	w.toolNames = append(w.toolNames, name)
	if w.toolErr != nil {
		return ecosystem.ToolResult{}, w.toolErr
	}
	return w.toolRes, nil
}

func provisioned() ecosystem.Provisioned {
	return ecosystem.Provisioned{
		Ref:    "env-1",
		Status: ecosystem.StatusActive,
		Units: []ecosystem.ProvisionedUnit{
			{Name: "web", Ref: "ctr-web", Status: ecosystem.StatusActive},
			{Name: "api", Ref: "ctr-api", Status: ecosystem.StatusActive},
		},
	}
}

// TestResolveWorkspaceRoutesToItsOwnUnit is the assertion the old session test made
// through a pod handle: a command for "web" must reach ctr-web and nothing else.
func TestResolveWorkspaceRoutesToItsOwnUnit(t *testing.T) {
	svc := &fakeSvc{execRes: ecosystem.ExecResult{Stdout: "ok"}}
	h := New(svc, Snapshot(provisioned()))

	env, ok := h.ResolveWorkspace("web")
	if !ok {
		t.Fatal("web did not resolve")
	}
	res, err := env.Exec(context.Background(), []string{"echo", "hi"}, "/workspace")
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "ok" {
		t.Errorf("stdout = %q", res.Stdout)
	}
	if len(svc.execRefs) != 1 || svc.execRefs[0] != "ctr-web" {
		t.Errorf("exec reached %v, want exactly ctr-web", svc.execRefs)
	}
}

func TestResolveWorkspaceRefusesAnUnknownName(t *testing.T) {
	h := New(&fakeSvc{}, Snapshot(provisioned()))
	if _, ok := h.ResolveWorkspace("nope"); ok {
		t.Fatal("resolved a workspace that is not in this host")
	}
}

func TestResolveWorkspaceAliasesAndSingleDefault(t *testing.T) {
	h := New(&fakeSvc{}, UnitsFrom(map[string]ecosystem.UnitRef{"acme__widgets": "unit"}))
	for _, alias := range []string{"", "acme/widgets", "widgets", "prefix__widgets"} {
		if _, ok := h.ResolveWorkspace(alias); !ok {
			t.Errorf("alias %q did not resolve", alias)
		}
	}
}

func TestWorkspaceNamesAreSortedAndComplete(t *testing.T) {
	h := New(&fakeSvc{}, Snapshot(provisioned()))
	got := h.WorkspaceNames()
	if len(got) != 2 || got[0] != "api" || got[1] != "web" {
		t.Fatalf("names = %v, want [api web]", got)
	}
}

// A unit with no ref is not a unit anybody can address, so it must not appear as
// one. This is the empty-success shape at the level of a name list.
func TestSnapshotSkipsUnitsWithNoRef(t *testing.T) {
	p := provisioned()
	p.Units = append(p.Units, ecosystem.ProvisionedUnit{Name: "ghost"})
	h := New(&fakeSvc{}, Snapshot(p))
	if _, ok := h.ResolveWorkspace("ghost"); ok {
		t.Fatal("a unit with no ref resolved")
	}
}

// The declaration decides whether tools exist, not what the service happens to
// implement. A driver can implement RunsTools and still not honour it.
func TestWorkspaceToolsFollowTheDeclarationAndNotTheType(t *testing.T) {
	t.Run("declared and implemented", func(t *testing.T) {
		svc := withTools{&fakeSvc{
			decl:    ecosystem.Declaration{Driver: "f", Capabilities: []ecosystem.Capability{ecosystem.CapTools}},
			toolRes: ecosystem.ToolResult{OK: true, Content: "done"},
		}}
		h := New(svc, Snapshot(provisioned()))
		tools := h.WorkspaceTools("api")
		if tools == nil {
			t.Fatal("a driver that declares tools returned none")
		}
		res, err := tools.RunTool(context.Background(), "list_dir", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK || res.Content != "done" {
			t.Errorf("result = %+v", res)
		}
		if len(svc.toolRefs) != 1 || svc.toolRefs[0] != "ctr-api" {
			t.Errorf("tool reached %v, want ctr-api", svc.toolRefs)
		}
		if len(svc.toolNames) != 1 || svc.toolNames[0] != "list_dir" {
			t.Errorf("tool names = %v", svc.toolNames)
		}
	})

	t.Run("implemented but not declared", func(t *testing.T) {
		svc := withTools{&fakeSvc{decl: ecosystem.Declaration{Driver: "f"}}}
		h := New(svc, Snapshot(provisioned()))
		if h.WorkspaceTools("api") != nil {
			t.Fatal("tools were offered by a driver that does not declare them")
		}
	})

	t.Run("declared but not implemented", func(t *testing.T) {
		svc := &fakeSvc{decl: ecosystem.Declaration{Driver: "f", Capabilities: []ecosystem.Capability{ecosystem.CapTools}}}
		h := New(svc, Snapshot(provisioned()))
		if h.WorkspaceTools("api") != nil {
			t.Fatal("tools were offered by a service that cannot run them")
		}
	})

	t.Run("unknown workspace", func(t *testing.T) {
		svc := withTools{&fakeSvc{decl: ecosystem.Declaration{Driver: "f", Capabilities: []ecosystem.Capability{ecosystem.CapTools}}}}
		h := New(svc, Snapshot(provisioned()))
		if h.WorkspaceTools("nope") != nil {
			t.Fatal("tools were offered for a workspace this host does not have")
		}
	})
}

// UnitsFrom is what a boot path hands over once every unit is up.
func TestUnitsFromSkipsEmptyEntries(t *testing.T) {
	u := UnitsFrom(map[string]ecosystem.UnitRef{"web": "ctr-web", "": "ctr-x", "ghost": ""})
	if names := u.Names(); len(names) != 1 || names[0] != "web" {
		t.Fatalf("names = %v, want [web]", names)
	}
}

// TestToolsTranslateUnsupportedToThePortSentinel pins the one thing the host has to
// do to an error on the way back. A driver that runs tools can still not have the
// tool being asked for: nkpod answers that per name. In process it arrives as the
// legacy sentinel wrapped in a contract error and errors.Is finds it either way; over
// the network the cause does not travel and only the code does. If the host did not
// translate, the remote path would hand a workspace tool an error it cannot classify
// and the tool would report a failure where it should have fallen back to a shell.
func TestToolsTranslateUnsupportedToThePortSentinel(t *testing.T) {
	t.Run("unsupported becomes the port sentinel", func(t *testing.T) {
		svc := &fakeSvc{
			decl:    ecosystem.Declaration{Driver: "d", Capabilities: []ecosystem.Capability{ecosystem.CapTools}},
			toolErr: ecosystem.Errorf(ecosystem.CodeUnsupported, "RunTool", "no tool %q", "list_dir"),
		}
		tools := New(withTools{svc}, Snapshot(provisioned())).WorkspaceTools("api")
		if tools == nil {
			t.Fatal("declared CapTools but got no endpoint")
		}
		_, err := tools.RunTool(context.Background(), "list_dir", nil)
		if !errors.Is(err, unit.ErrToolUnsupported) {
			t.Fatalf("err = %v, want the port sentinel", err)
		}
		// And it must still carry what the driver said, or a log of the fall-back says
		// nothing about which tool was missing.
		if !strings.Contains(err.Error(), "list_dir") {
			t.Fatalf("translation dropped the reason: %v", err)
		}
	})

	t.Run("any other failure stays a failure", func(t *testing.T) {
		svc := &fakeSvc{
			decl:    ecosystem.Declaration{Driver: "d", Capabilities: []ecosystem.Capability{ecosystem.CapTools}},
			toolErr: ecosystem.Errorf(ecosystem.CodeInternal, "RunTool", "nkpod crashed"),
		}
		tools := New(withTools{svc}, Snapshot(provisioned())).WorkspaceTools("api")
		_, err := tools.RunTool(context.Background(), "list_dir", nil)
		if err == nil {
			t.Fatal("expected the failure to surface")
		}
		// Translating this one too would turn every tool outage into a silent shell
		// fall-back — slower, different output, and no sign anything went wrong.
		if errors.Is(err, unit.ErrToolUnsupported) {
			t.Fatalf("a crash must not read as an absent tool: %v", err)
		}
	})
}
