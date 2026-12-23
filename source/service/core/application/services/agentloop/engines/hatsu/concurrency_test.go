package hatsu

import (
	"testing"

	"naokiagents/service/core/ports/output"
)

// http_request also writes, so a batch that contains it runs in order.
func TestAllReadOnly_HTTPRequestIsNot(t *testing.T) {
	read := output.LLMToolCall{Name: "read_file"}
	if !allReadOnly([]output.LLMToolCall{read, {Name: "web_fetch"}}) {
		t.Fatal("reads must be allowed to run at the same time")
	}
	if allReadOnly([]output.LLMToolCall{read, {Name: "http_request"}}) {
		t.Fatal("http_request must not run concurrently")
	}
}
