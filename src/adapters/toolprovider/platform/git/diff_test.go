package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestDiffHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git diff --cached"] = "diff --git a/file.go"

	handler := git.NewDiffHandler("/workspace", r)
	args, _ := json.Marshal(map[string]any{"staged": true})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "diff") {
		t.Errorf("expected diff output: %s", out)
	}
}
