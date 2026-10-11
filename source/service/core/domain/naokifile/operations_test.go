package naokifile_test

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func docWithScripts(names ...string) naokifile.Naokifile {
	scripts := map[string]naokifile.Script{}
	for _, name := range names {
		scripts[name] = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}
	}
	return naokifile.Naokifile{Workflows: naokifile.Workflows{Scripts: scripts}}
}

func TestSupportedOperations_buildIsAlwaysOffered(t *testing.T) {
	ops := naokifile.SupportedOperations(naokifile.Naokifile{})
	if len(ops) != 1 || ops[0] != naokifile.OperationBuild {
		t.Fatalf("bare document should offer BUILD only, got %v", ops)
	}
}

func TestSupportedOperations_smokeNeedsCheck(t *testing.T) {
	ops := naokifile.SupportedOperations(docWithScripts(naokifile.CheckScriptName))
	if !contains(ops, naokifile.OperationSmoke) {
		t.Fatalf("CHECK should unlock SMOKE, got %v", ops)
	}
}

func TestSupportedOperations_runNeedsRunScript(t *testing.T) {
	if contains(naokifile.SupportedOperations(docWithScripts("CHECK")), naokifile.OperationRun) {
		t.Fatal("RUN offered without a RUN script")
	}
	if !contains(naokifile.SupportedOperations(docWithScripts("RUN")), naokifile.OperationRun) {
		t.Fatal("RUN script should unlock RUN")
	}
}

func TestSupportedOperations_buildServeNeedsBuildAndStart(t *testing.T) {
	if contains(naokifile.SupportedOperations(docWithScripts("BUILD")), naokifile.OperationBuildServe) {
		t.Fatal("BUILD_SERVE offered without START")
	}
	if !contains(naokifile.SupportedOperations(docWithScripts("BUILD", "START")), naokifile.OperationBuildServe) {
		t.Fatal("BUILD+START should unlock BUILD_SERVE")
	}
}

// An empty script body is a declaration with nothing to execute; offering the
// operation would only produce a worker failure.
func TestSupportedOperations_emptyScriptDoesNotUnlock(t *testing.T) {
	doc := naokifile.Naokifile{Workflows: naokifile.Workflows{
		Scripts: map[string]naokifile.Script{naokifile.CheckScriptName: {}},
	}}
	if contains(naokifile.SupportedOperations(doc), naokifile.OperationSmoke) {
		t.Fatal("empty CHECK should not unlock SMOKE")
	}
}

func TestScriptNames_sorted(t *testing.T) {
	names := naokifile.ScriptNames(docWithScripts("RUN", "CHECK", "SETUP"))
	want := []string{"CHECK", "RUN", "SETUP"}
	if len(names) != len(want) {
		t.Fatalf("got %v want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("got %v want %v", names, want)
		}
	}
}

func contains(ops []naokifile.Operation, want naokifile.Operation) bool {
	for _, op := range ops {
		if op == want {
			return true
		}
	}
	return false
}
