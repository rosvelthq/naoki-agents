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
// It exists because of a measurement taken when the legacy in-process port was
// imported by 127 files. Outside the drivers themselves, 99 — and they were not
// 99 consumers of the same thing:
//
//	34 declared the driver handle and called no method on it at all.
//	33 called Exec, 116 times between them.
//	~25 provisioned: they named the driver, the ecosystem or a spec.
//	~6 needed one of Key, Ref, Spec, Status or Disconnect.
//
// 41 of the Exec-only files are workspace tools — read a file, make a commit,
// run a shell. A tool does not provision anything and cannot tear anything
// down; it runs one command inside a workspace that already exists. Handing it
// a six-method handle to a driver it must never drive is how the port ended up
// threaded through the whole application layer. This package is what unpicked
// that: nothing under core/application names the legacy port any more.
package unit

import (
	"context"
	"encoding/json"

	"errors"

	"naokiagents/services/ecosystem"
)

// Result is the outcome of a command that ran to completion. A non-zero
// ExitCode is a result, not an error.
//
// It is an alias and not a struct of its own, and that is what let the swap
// happen at all. Go satisfies an interface by exact signature, so while both the
// legacy port and the contract were live, a driver could only satisfy Executor
// without an adapter if the return type was literally the same type. The alias
// was the seam: nothing converted anything at any boundary, and the compiler
// proved the swap changed no behaviour.
//
// The legacy port is gone from this layer now, so the alias no longer bridges
// two worlds — it just says the outcome of a command is the contract's.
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

// ErrToolUnsupported is this unit not having the named tool. It is part of the
// port because a tool that asks for one has to be able to fall back: nkpod
// answers per tool name, so "this unit runs tools" and "this unit runs THIS
// tool" are different questions and only the second can be asked by asking.
//
// It is this package's own error and not the legacy port's. Nothing compares the
// two: a driver's refusal reaches the contract as CodeUnsupported, and the tools
// host — the one place holding both the contract and this port — turns that code
// back into this sentinel. The identity the alias used to provide was never what
// made the fallback work; the code was.
var ErrToolUnsupported = errors.New("unit: tool not supported")
