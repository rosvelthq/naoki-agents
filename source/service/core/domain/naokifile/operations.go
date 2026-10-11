package naokifile

import "sort"

// CheckScriptName is the smoke workflow: its presence is what makes a successful
// SMOKE a precondition for promotion.
const CheckScriptName = "CHECK"

// SupportedOperations reports the operations a parsed document can actually
// serve, in pipeline order.
//
// The Lab used to offer a fixed list of all four, so Verify was clickable on
// documents with nothing to verify and the failure only surfaced in the worker.
// Derive the surface from the document instead.
func SupportedOperations(nf Naokifile) []Operation {
	// BUILD is unconditional: IMAGE.BUILD is required by the schema.
	ops := []Operation{OperationBuild}
	if hasScript(nf, CheckScriptName) {
		ops = append(ops, OperationSmoke)
	}
	if hasScript(nf, RunScriptName) {
		ops = append(ops, OperationRun)
	}
	// BUILD_SERVE is the long-running pair (Q10µ run_mode=build_start).
	if hasScript(nf, BuildScriptName) && hasScript(nf, StartScriptName) {
		ops = append(ops, OperationBuildServe)
	}
	return ops
}

// IsImplemented reports whether the evaluation pipeline can actually execute an
// operation today.
//
// Only BUILD can. SMOKE, RUN and BUILD_SERVE exist end to end on paper — enum,
// request validation, pipeline methods — but every pipeline method returns
// NaokifileOperationNotImplemented, and the worker never reads Operation at all:
// it runs the same build+agent loop for whatever was requested. So a job labeled
// SMOKE succeeds by building, which is exactly how a CHECK document could pass a
// promotion gate that demands a green SMOKE.
//
// Offering these in the Lab is theatre until the pipeline dispatches on
// operation. Delete this function when it does.
func IsImplemented(op Operation) bool {
	return op == OperationBuild
}

// ScriptNames lists the WORKFLOWS.SCRIPTS entries the Lab can offer to run,
// sorted so the picker is stable across reloads.
func ScriptNames(nf Naokifile) []string {
	if len(nf.Workflows.Scripts) == 0 {
		return nil
	}
	names := make([]string, 0, len(nf.Workflows.Scripts))
	for name := range nf.Workflows.Scripts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func hasScript(nf Naokifile, name string) bool {
	script, ok := nf.Workflows.Scripts[name]
	return ok && len(script) > 0
}
