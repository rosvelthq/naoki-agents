package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestStatusHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git status"] = "## main\n M file.go"

	handler := git.NewStatusHandler("/workspace", r)
	out, err := handler(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "main") {
		t.Errorf("expected branch info: %s", out)
	}
}
