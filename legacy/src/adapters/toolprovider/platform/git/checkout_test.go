package git_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/git"
)

func TestCheckoutHandler(t *testing.T) {
	r := newMockRunner()
	r.outputs["git checkout"] = ""

	handler := git.NewCheckoutHandler("/workspace", r)

	t.Run("existing branch", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"branch": "develop"})
		_, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		last := r.calls[len(r.calls)-1]
		if !strings.Contains(last, "checkout develop") {
			t.Errorf("expected checkout develop: %s", last)
		}
	})

	t.Run("create branch", func(t *testing.T) {
		args, _ := json.Marshal(map[string]any{"branch": "feature", "create": true})
		_, err := handler(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		last := r.calls[len(r.calls)-1]
		if !strings.Contains(last, "-b feature") {
			t.Errorf("expected -b flag: %s", last)
		}
	})
}
