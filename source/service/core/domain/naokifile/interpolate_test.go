package naokifile

import (
	"reflect"
	"testing"
)

func TestInterpolate_Precedence(t *testing.T) {
	scopes := []map[string]string{
		{"A": "job"},
		{"A": "wf", "B": "wf"},
		{"C": "img"},
		{"D": "secret"},
	}
	got, gaps := Interpolate("${A}/${B}/${C}/${D}/${MISSING:-fallback}", scopes)
	if got != "job/wf/img/secret/fallback" {
		t.Fatalf("got %q", got)
	}
	if len(gaps) != 0 {
		t.Fatalf("gaps: %v", gaps)
	}
}

func TestInterpolate_Unbound(t *testing.T) {
	_, gaps := Interpolate("x=${UNKNOWN}", nil)
	if !reflect.DeepEqual(gaps, []string{"UNKNOWN"}) {
		t.Fatalf("gaps: %v", gaps)
	}
}

func TestResolveVariables_Chain(t *testing.T) {
	env := Environment{
		Arguments: map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
		Variables: map[string]string{
			"PATH": "${DOTNET_ROOT}:${PATH:-/bin}",
		},
	}
	out, gaps := ResolveVariables(env, nil)
	if len(gaps) != 0 {
		t.Fatalf("gaps: %v", gaps)
	}
	want := "/usr/share/dotnet:/bin"
	if out["PATH"] != want {
		t.Fatalf("PATH: got %q want %q", out["PATH"], want)
	}
}

func TestFlattenRuns_SETScopedToSiblings(t *testing.T) {
	script := Script{
		{Kind: ActionSet, Set: "CI=true"},
		{Kind: ActionRun, Run: "echo ${CI}"},
		{Kind: ActionStep, Label: "inner", Actions: []Action{
			{Kind: ActionSet, Set: "X=1"},
			{Kind: ActionRun, Run: "echo ${X}-${CI}"},
		}},
		{Kind: ActionRun, Run: "echo ${X:-missing}"},
	}
	runs, gaps := FlattenRuns(script, nil)
	if len(gaps) != 0 {
		t.Fatalf("gaps: %v", gaps)
	}
	want := []string{"echo true", "echo 1-true", "echo missing"}
	if !reflect.DeepEqual(runs, want) {
		t.Fatalf("runs: %#v", runs)
	}
}

func TestFlattenRuns_ParallelSequential(t *testing.T) {
	script := Script{
		{Kind: ActionParallel, Label: "p", Actions: []Action{
			{Kind: ActionRun, Run: "a"},
			{Kind: ActionRun, Run: "b"},
		}},
	}
	runs, _ := FlattenRuns(script, nil)
	if !reflect.DeepEqual(runs, []string{"a", "b"}) {
		t.Fatalf("runs: %#v", runs)
	}
}

func TestScriptInterpScopes_Order(t *testing.T) {
	scopes := ScriptInterpScopes(
		map[string]string{"K": "job"},
		map[string]string{"K": "wf"},
		map[string]string{"K": "img"},
		map[string]string{"K": "sec"},
	)
	got, _ := Interpolate("${K}", scopes)
	if got != "job" {
		t.Fatalf("got %q", got)
	}
}

// An NKI reference with a default must reach the boot-time resolver untouched: resolving
// it while building env values always picked the default (the API URL became localhost).
func TestInterpolate_LeavesNkiReferencesForBoot(t *testing.T) {
	scopes := []map[string]string{{"OTHER": "x"}}
	for _, raw := range []string{
		"${nki.service.api.url:-http://localhost:3001}",
		"${nki.service.api.net_url}",
		"${NKI__SERVICE__API__URL:-http://localhost:3001}",
	} {
		got, gaps := Interpolate(raw, scopes)
		if got != raw || len(gaps) != 0 {
			t.Fatalf("Interpolate(%q) = %q, gaps %v; want it untouched", raw, got, gaps)
		}
	}
	got, _ := Interpolate("${OTHER}/${nki.service.web.url:-http://localhost}", scopes)
	if got != "x/${nki.service.web.url:-http://localhost}" {
		t.Fatalf("mixed = %q", got)
	}
}

