package tools

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func init() {
	registerVirtual("done", done)
	registerVirtual("give_up", giveUp)
}

type doneArgs struct {
	Summary string `json:"summary"`
}

// done signals the loop to exit cleanly with StatusSucceeded /
// StoppedReasonDone. The summary is echoed back so the model sees the
// loop accepted its verdict.
func done(_ context.Context, _ output.ContainerRuntime, _ string, raw json.RawMessage) (Result, error) {
	var a doneArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	return Result{
		Content: a.Summary,
		Abort:   true,
		Stop:    ticketexecution.StoppedReasonDone,
	}, nil
}

type giveUpArgs struct {
	Reason string `json:"reason"`
}

// giveUp signals the loop to exit with StatusGaveUp /
// StoppedReasonGaveUp — the model has decided it cannot complete the
// task. The reason is echoed back as the tool result.
func giveUp(_ context.Context, _ output.ContainerRuntime, _ string, raw json.RawMessage) (Result, error) {
	var a giveUpArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	return Result{
		Content: a.Reason,
		Abort:   true,
		Stop:    ticketexecution.StoppedReasonGaveUp,
	}, nil
}
