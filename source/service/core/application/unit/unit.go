// Package unit is the narrow port for running a command inside one execution
// unit. It is what the workspace tools need, and nothing more.
//
// # Why it lives here and not under core/ports/output/
//
// That was the first attempt and rulecheck refused it, correctly. RAP-01 says a
// library must not import an output port -- "holding a port makes it
// orchestration, which belongs to a use case" -- so putting the narrow port
// there renamed 43 baselined violations instead of removing them: 43 entries
// fixed, 46 new, net worse. The checker caught it in one run.
//
// A narrow interface declared for the consumer is what the rule actually wants,
// and what the migration README asks for: the consumer declares the port it
// needs where it uses it. So it sits beside interfaces/, outside the library
// scope, with exactly one dependency.
//
// It exists because of a measurement. core/ports/output/pod is imported by 127
// files. Outside the drivers themselves, 99 — and they are not 99 consumers of
// the same thing:
//
//	34 declare pod.Pod and call no method on it at all. They carry the type.
//	33 call Exec, 116 times between them.
//	~25 provision: they name pod.Driver, pod.Ecosystem or pod.Spec.
//	~6 need one of Key, Ref, Spec, Status or Disconnect.
//
// 41 of the Exec-only files are workspace tools — read a file, make a commit,
// run a shell. A tool does not provision anything and cannot tear anything
// down; it runs one command inside a workspace that already exists. Handing it
// a six-method handle to a driver it must never drive is how the port ended up
// threaded through the whole application layer, and why the old tree cannot be
// retired while 69 files name its types.
package unit

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/ports/output/pod"
	"naokiagents/services/ecosystem"
)

// Result is the outcome of a command that ran to completion. A non-zero
// ExitCode is a result, not an error.
//
// It is an alias and not a struct of its own, and that is the load-bearing
// decision in this package. Go satisfies an interface by exact signature, so an
// existing pod.Pod can only satisfy Executor without an adapter if the return
// type is literally the same type. The alias is therefore the seam: 60 files
// stop naming pod today, nothing converts anything at any boundary, and the
// compiler proves the swap changed no behaviour.
//
// That line has now changed, which is what it was written for. The definition
// lives in the contract and the legacy port aliases it, so pod.ExecResult,
// ecosystem.ExecResult and this are one type: the drivers keep satisfying this
// port, and nothing converts anything anywhere.
type Result = ecosystem.ExecResult

// Executor is one running unit a command can be run inside.
//
// The workdir argument defaults to the unit's own working directory when empty,
// which is the behaviour every driver already has. A non-zero exit code comes
// back in Result; an error means the command could not be run or its outcome is
// unknown.
type Executor interface {
	Exec(ctx context.Context, argv []string, workdir string) (Result, error)
}

// Compile-time proof that the port this narrows is still satisfied by it. If
// pod.Pod ever changes shape, this fails here rather than in sixty call sites.
var _ Executor = (pod.Pod)(nil)

// ToolResult is the outcome of a tool call. The contract's type, for the same
// reason Result is.
type ToolResult = ecosystem.ToolResult

// Tools is the optional in-unit tool endpoint — nkpod's /tools/ — as the workspace
// tools need it: run one named tool inside this unit.
//
// It is a second narrow port rather than a method on Executor because it is
// genuinely optional. Only the microVM driver implements it; docker, mock and
// some drivers do not, and a tool that asks for it has to be able to find out. The
// Host is the single place allowed to answer that question, which is why nothing
// downstream type-asserts.
type Tools interface {
	RunTool(ctx context.Context, name string, args json.RawMessage) (ToolResult, error)
}

// Compile-time proof that the port this narrows is still satisfied by it.
var _ Tools = (pod.Tools)(nil)

// ErrToolUnsupported is this unit not having the named tool. It is part of the port
// because a tool that asks for one has to be able to fall back: nkpod answers it per
// tool name, so "this unit runs tools" and "this unit runs THIS tool" are different
// questions and only the second one can be asked by asking.
//
// It is the legacy sentinel itself, not a new error, so a handle obtained the old way
// keeps matching. What does not survive is the wrapping: across a process boundary the
// contract sends a code and not a cause, so whoever holds the contract error — the
// tools host, which already reads the declaration — is what translates it back to
// this. A consumer branches on its own port's sentinel and never on a code.
var ErrToolUnsupported = pod.ErrToolUnsupported
