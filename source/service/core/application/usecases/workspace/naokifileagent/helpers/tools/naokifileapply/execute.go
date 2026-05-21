package naokifileapply

import (
	"context"
	"encoding/json"
	"fmt"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var nf naokifile.Naokifile
	if err := json.Unmarshal(call.Arguments, &nf); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid JSON: %v", err)}, nil
	}
	canonical, err := t.parser.Marshal(nf)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("marshal error: %v", err)}, nil
	}
	if _, err := t.parser.Parse(ctx, canonical); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("validation error: %v", err)}, nil
	}
	t.store.SetCanonical(canonical)
	return agentloopsvc.ToolOutput{Content: fmt.Sprintf("ok — naokifile applied (%d bytes)", len(canonical))}, nil
}
