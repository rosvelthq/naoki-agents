package naokifile

// Operation is an action a NAOKIFILE document can be put through: build the
// image it declares, run its CHECK script, run the workflow, or serve it.
type Operation string

const (
	OperationBuild      Operation = "BUILD"
	OperationSmoke      Operation = "SMOKE"
	OperationRun        Operation = "RUN"
	OperationBuildServe Operation = "BUILD_SERVE"
)

var validOperations = map[Operation]bool{
	OperationBuild:      true,
	OperationSmoke:      true,
	OperationRun:        true,
	OperationBuildServe: true,
}

func (o Operation) IsValid() bool { return validOperations[o] }

func (o Operation) String() string { return string(o) }

// CheckScriptName is the smoke workflow: its presence is what makes a
// successful SMOKE a precondition for calling a change verified.
const CheckScriptName = "CHECK"

// IsImplemented reports whether an operation can actually be executed today.
//
// Only BUILD can. SMOKE, RUN and BUILD_SERVE exist on paper, but nothing
// dispatches on the operation: the same build path runs whatever was asked, so
// a document with a CHECK script could "pass" a smoke that never ran.
//
// Telling an agent to run one of them would be theatre, and gating its work on
// one would be a trap — it would be asked for something no tool can do. Both
// the authoring skill and the completion gate ask here first. Delete this
// function when the operations really dispatch.
func IsImplemented(op Operation) bool {
	return op == OperationBuild
}
