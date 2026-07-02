package naokifile

// ActionKind discriminates NScript action nodes.
type ActionKind string

const (
	ActionRun      ActionKind = "RUN"
	ActionSet      ActionKind = "SET"
	ActionStep     ActionKind = "STEP"
	ActionParallel ActionKind = "PARALLEL"
)

// Action is one node in an NScript body (BUILD, VERIFY, or SCRIPTS slot).
type Action struct {
	Kind    ActionKind `json:"kind"`
	Run     string     `json:"run,omitempty"`
	Set     string     `json:"set,omitempty"`
	Label   string     `json:"label,omitempty"`
	Actions []Action   `json:"actions,omitempty"`
}

// Script is an ordered NScript body.
type Script []Action

// RunsSequential collects RUN commands in depth-first order. STEP and PARALLEL
// children are walked sequentially; true PARALLEL execution is the NScript
// executor's job in WORKFLOWS.SCRIPTS (Phase 7).
func RunsSequential(script Script) []string {
	var out []string
	var walk func([]Action)
	walk = func(actions []Action) {
		for _, a := range actions {
			switch a.Kind {
			case ActionRun:
				out = append(out, a.Run)
			case ActionSet:
			case ActionStep, ActionParallel:
				walk(a.Actions)
			}
		}
	}
	walk(script)
	return out
}
