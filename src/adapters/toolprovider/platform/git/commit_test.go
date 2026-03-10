package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestCommitHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git add"] = ""
	r.outputs["git commit"] = "[main abc1234] test commit"

	handler := git.NewCommitHandler("/workspace", r)
	args, _ := json.Marshal(map[string]any{"message": "test commit"})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "abc1234") {
		t.Errorf("expected commit hash: %s", out)
	}

	// Verify git add -A was called
	found := false
	for _, c := range r.calls {
		if strings.Contains(c, "add -A") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected git add -A, got calls: %v", r.calls)
	}
}
