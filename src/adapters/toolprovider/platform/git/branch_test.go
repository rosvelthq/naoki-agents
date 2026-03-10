package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestBranchHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git branch"] = "* main\n  develop"

	handler := git.NewBranchHandler("/workspace", r)
	args, _ := json.Marshal(map[string]any{})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "main") {
		t.Errorf("expected branches: %s", out)
	}
}
