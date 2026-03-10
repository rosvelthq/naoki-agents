package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestLogHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git log"] = "abc1234 initial commit"

	handler := git.NewLogHandler("/workspace", r)
	args, _ := json.Marshal(map[string]any{"count": 5, "oneline": true})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "abc1234") {
		t.Errorf("expected log output: %s", out)
	}
}
