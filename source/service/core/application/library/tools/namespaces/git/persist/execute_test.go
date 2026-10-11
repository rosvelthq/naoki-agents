package persist

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/services/agentruntime/tools/unit"
)

type scriptedEnv struct {
	calls     [][]string
	responses map[string]unit.Result
}

func (e *scriptedEnv) Key() string       { return "ws" }
func (e *scriptedEnv) Ref() string       { return "ws" }
func (e *scriptedEnv) Disconnect() error { return nil }

func (e *scriptedEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	e.calls = append(e.calls, append([]string{}, command...))
	key := strings.Join(command, " ")
	for prefix, res := range e.responses {
		if key == prefix || strings.HasPrefix(key, prefix) {
			return res, nil
		}
	}
	return unit.Result{ExitCode: 1, Stderr: "unexpected: " + key}, nil
}

func inspectOut(branch, head string, dirty, ahead bool) unit.Result {
	return unit.Result{ExitCode: 0, Stdout: strings.Join([]string{
		"REPO=true",
		"BRANCH=" + branch,
		"HEAD=" + head,
		"DIRTY=" + boolStr(dirty),
		"AHEAD=" + boolStr(ahead),
		"",
	}, "\n")}
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func TestRun_CleanInSync(t *testing.T) {
	env := &scriptedEnv{responses: map[string]unit.Result{
		"sh -c":                                inspectOut("naoki/exec/1", "abc", false, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: ""},
	}}
	res, err := Run(context.Background(), env, json.RawMessage(`{"message":"chore: save"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "nothing to persist") {
		t.Fatalf("content = %q", res.Content)
	}
}

func TestRun_SecretPathRefused(t *testing.T) {
	env := &scriptedEnv{responses: map[string]unit.Result{
		"sh -c":                                inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain": {ExitCode: 0, Stdout: "?? .env\n"},
	}}
	res, err := Run(context.Background(), env, json.RawMessage(`{"message":"chore: save"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "secret-like") {
		t.Fatalf("content = %q", res.Content)
	}
	for _, c := range env.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "push") {
			t.Fatalf("must not push when secrets present: %v", env.calls)
		}
	}
}

func TestRun_ProtectedGitignoreRefused(t *testing.T) {
	env := &scriptedEnv{responses: map[string]unit.Result{
		"sh -c":                                  inspectOut("naoki/exec/1", "abc", true, false),
		"git -C /workspace status --porcelain":   {ExitCode: 0, Stdout: " M .gitignore\n M src/main.go\n"},
		"cat /workspace/.gitignore":              {ExitCode: 0, Stdout: "node_modules/\n.naoki/\n"},
		"git -C /workspace show HEAD:.gitignore": {ExitCode: 0, Stdout: "node_modules/\n"},
	}}
	res, err := Run(context.Background(), env, json.RawMessage(`{"message":"chore: save"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "refusing") || !strings.Contains(res.Content, ".naoki") {
		t.Fatalf("content = %q", res.Content)
	}
	for _, c := range env.calls {
		if strings.Contains(strings.Join(c, " "), "push") {
			t.Fatalf("must not push: %v", env.calls)
		}
	}
}

func TestRun_JunkIgnoredThenCommitPush(t *testing.T) {
	seq := &seqEnv{steps: []unit.Result{
		inspectOut("naoki/exec/1", "abc", true, false),                          // sh -c inspect
		{ExitCode: 0, Stdout: "?? node_modules/pkg/index.js\n?? src/main.go\n"}, // status
		{ExitCode: 1, Stderr: "missing"},                                        // protected check: cat .gitignore (no HEAD show when missing)
		{ExitCode: 1, Stderr: "missing"},                                        // append: cat .gitignore
		{ExitCode: 0},                                                           // append: write .gitignore
		{ExitCode: 0},                                                           // git rm --cached node_modules
		{ExitCode: 0, Stdout: "?? src/main.go\n?? .gitignore\n"},                // status after ignore
		{ExitCode: 0, Stdout: "\n# naoki persist\nnode_modules/\n"},             // protected check: cat
		{ExitCode: 1, Stderr: "missing"},                                        // protected check: git show HEAD
		{ExitCode: 0},                                                           // add
		{ExitCode: 0},                                                           // commit
		{ExitCode: 0},                                                           // push
		{ExitCode: 0, Stdout: "def\n"},                                          // rev-parse
		{ExitCode: 0, Stdout: ""},                                               // final status
	}}
	res, err := Run(context.Background(), seq, json.RawMessage(`{"message":"chore: save"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "persisted") {
		t.Fatalf("content = %q", res.Content)
	}
	var sawForce bool
	var sawRmCached bool
	for _, c := range seq.calls {
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "push --force") {
			sawForce = true
		}
		if strings.Contains(joined, "rm") && strings.Contains(joined, "--cached") {
			sawRmCached = true
		}
	}
	if !sawForce {
		t.Fatalf("expected force push on naoki/* branch, calls=%v", seq.calls)
	}
	if !sawRmCached {
		t.Fatalf("expected git rm --cached for junk dirs, calls=%v", seq.calls)
	}
}

type seqEnv struct {
	i     int
	steps []unit.Result
	calls [][]string
}

func (e *seqEnv) Key() string       { return "ws" }
func (e *seqEnv) Ref() string       { return "ws" }
func (e *seqEnv) Disconnect() error { return nil }

func (e *seqEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	e.calls = append(e.calls, append([]string{}, command...))
	if e.i >= len(e.steps) {
		return unit.Result{ExitCode: 1, Stderr: "unexpected: " + strings.Join(command, " ")}, nil
	}
	res := e.steps[e.i]
	e.i++
	return res, nil
}

func TestGates_SecretAndJunk(t *testing.T) {
	if got := findSecretPaths([]string{"src/app.go", ".env", "certs/server.pem"}); len(got) != 2 {
		t.Fatalf("secrets = %v", got)
	}
	if got := findSecretPaths([]string{".ENV", "config/.Env.local"}); len(got) != 2 {
		t.Fatalf("case-insensitive secrets = %v", got)
	}
	if got := findJunkDirs([]string{"node_modules/x", "src/main.go", "vendor/pkg"}); len(got) != 2 {
		t.Fatalf("junk = %v", got)
	}
}

func TestPorcelainPaths(t *testing.T) {
	got := porcelainPaths(" M src/a.go\n?? .env\nR  old.go -> new.go\n")
	if len(got) != 3 || got[2] != "new.go" {
		t.Fatalf("got = %v", got)
	}
	arrowName := porcelainPaths(" M \"file -> weird.txt\"\n")
	if len(arrowName) != 1 || arrowName[0] != "file -> weird.txt" {
		t.Fatalf("arrow filename = %v", arrowName)
	}
	renameQuoted := porcelainPaths("R  \"old name.txt\" -> \"new name.txt\"\n")
	if len(renameQuoted) != 1 || renameQuoted[0] != "new name.txt" {
		t.Fatalf("rename quoted = %v", renameQuoted)
	}
}
