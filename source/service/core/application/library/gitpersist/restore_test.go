package gitpersist

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/unit"
)

// orderedEnv answers commands strictly in order and records them, so a test
// pins the exact git sequence a restore runs.
type orderedEnv struct {
	t     *testing.T
	steps []step
	calls []string
}

type step struct {
	cmd string // the command joined by spaces; a trailing "*" matches a prefix
	res unit.Result
}

func (e *orderedEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	got := strings.Join(command, " ")
	e.calls = append(e.calls, got)
	if len(e.calls) > len(e.steps) {
		e.t.Fatalf("unexpected command #%d: %s", len(e.calls), got)
	}
	want := e.steps[len(e.calls)-1]
	if p, ok := strings.CutSuffix(want.cmd, "*"); ok {
		if !strings.HasPrefix(got, p) {
			e.t.Fatalf("command #%d = %q, want prefix %q", len(e.calls), got, p)
		}
	} else if got != want.cmd {
		e.t.Fatalf("command #%d = %q, want %q", len(e.calls), got, want.cmd)
	}
	return want.res, nil
}

func (e *orderedEnv) done() {
	e.t.Helper()
	if len(e.calls) != len(e.steps) {
		e.t.Fatalf("ran %d commands, want %d: %v", len(e.calls), len(e.steps), e.calls)
	}
}

const (
	restoreTarget = "1111111111111111111111111111111111111111"
	restoreHead   = "2222222222222222222222222222222222222222"
	restoreNew    = "3333333333333333333333333333333333333333"
	restoreBranch = "naoki/exec/t1/1"
	restoreMsg    = "Restore to before: «add the login page»"
	freshURL      = "https://x-access-token:fresh@github.com/acme/web.git"
)

func ok(stdout string) unit.Result { return unit.Result{Stdout: stdout} }

func refresh(context.Context) (string, error) { return freshURL, nil }

func TestRestore_CommitsTheOldTreeAndPushesNormally(t *testing.T) {
	env := &orderedEnv{t: t, steps: []step{
		{"sh -c *", inspectOut(restoreBranch, restoreHead, false, false)},
		{"git -C /workspace cat-file -e " + restoreTarget + "^{commit}", ok("")},
		{"git -C /workspace restore --source=" + restoreTarget + " --staged --worktree :/", ok("")},
		{"git -C /workspace diff --cached --quiet", unit.Result{ExitCode: 1}},
		{"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m " + restoreMsg, ok("")},
		{"git -C /workspace rev-parse HEAD", ok(restoreNew + "\n")},
		{"git -C /workspace remote set-url origin " + freshURL, ok("")},
		// Never --force: the restore is a new commit on top, history stays.
		{"git -C /workspace push --set-upstream origin HEAD:" + restoreBranch, ok("")},
	}}
	res, err := Restore(context.Background(), env, restoreTarget, RestoreOptions{Message: restoreMsg, RefreshRemoteURL: refresh})
	if err != nil {
		t.Fatal(err)
	}
	env.done()
	if !res.Committed || !res.Pushed || res.HeadSHA != restoreNew || res.Branch != restoreBranch {
		t.Fatalf("res = %+v", res)
	}
}

// A shallow clone lacks the commit: it is fetched (alone) with a fresh token.
func TestRestore_FetchesAMissingCommit(t *testing.T) {
	env := &orderedEnv{t: t, steps: []step{
		{"sh -c *", inspectOut(restoreBranch, restoreHead, false, false)},
		{"git -C /workspace cat-file -e " + restoreTarget + "^{commit}", unit.Result{ExitCode: 128}},
		{"git -C /workspace remote set-url origin " + freshURL, ok("")},
		{"git -C /workspace fetch --no-tags --depth=1 origin " + restoreTarget, ok("")},
		{"git -C /workspace restore --source=" + restoreTarget + " --staged --worktree :/", ok("")},
		// The files already match: nothing to commit, nothing to push.
		{"git -C /workspace diff --cached --quiet", ok("")},
	}}
	res, err := Restore(context.Background(), env, restoreTarget, RestoreOptions{Message: restoreMsg, RefreshRemoteURL: refresh})
	if err != nil {
		t.Fatal(err)
	}
	env.done()
	if res.Committed || res.Pushed || res.HeadSHA != restoreHead {
		t.Fatalf("res = %+v", res)
	}
}

// Uncommitted work is persisted (normal push) before the restore overwrites it.
func TestRestore_SavesUncommittedWorkFirst(t *testing.T) {
	env := &orderedEnv{t: t, steps: []step{
		{"sh -c *", inspectOut(restoreBranch, restoreHead, true, false)},
		// Persist: its own inspect, status, .gitignore scrub, add, commit, push.
		{"sh -c *", inspectOut(restoreBranch, restoreHead, true, false)},
		{"git -C /workspace status --porcelain", ok(" M app.go\n")},
		{"cat /workspace/.gitignore", unit.Result{ExitCode: 1}},
		{"git -C /workspace add -A", ok("")},
		{"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m " + DefaultPreRestoreMessage, ok("")},
		{"git -C /workspace remote set-url origin " + freshURL, ok("")},
		{"git -C /workspace push --set-upstream origin HEAD:" + restoreBranch, ok("")},
		{"git -C /workspace rev-parse HEAD", ok(restoreHead + "\n")},
		{"git -C /workspace cat-file -e " + restoreTarget + "^{commit}", ok("")},
		{"git -C /workspace restore --source=" + restoreTarget + " --staged --worktree :/", ok("")},
		{"git -C /workspace diff --cached --quiet", unit.Result{ExitCode: 1}},
		{"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m " + restoreMsg, ok("")},
		{"git -C /workspace rev-parse HEAD", ok(restoreNew + "\n")},
		{"git -C /workspace remote set-url origin " + freshURL, ok("")},
		{"git -C /workspace push --set-upstream origin HEAD:" + restoreBranch, ok("")},
	}}
	res, err := Restore(context.Background(), env, restoreTarget, RestoreOptions{Message: restoreMsg, RefreshRemoteURL: refresh})
	if err != nil {
		t.Fatal(err)
	}
	env.done()
	if !res.Pushed || res.HeadSHA != restoreNew {
		t.Fatalf("res = %+v", res)
	}
}

func TestRestore_StopsAndNamesTheStep(t *testing.T) {
	cases := []struct {
		name  string
		sha   string
		steps []step
		want  RestoreStep
		// committed: the workspace was restored though the push failed.
		committed bool
	}{
		{name: "not a sha", sha: "main", want: RestoreInspect},
		{name: "not a repo", sha: restoreTarget, want: RestoreInspect, steps: []step{
			{"sh -c *", ok("REPO=false\n")},
		}},
		{name: "detached head", sha: restoreTarget, want: RestoreInspect, steps: []step{
			{"sh -c *", inspectOut("HEAD", restoreHead, false, false)},
		}},
		{name: "protected branch", sha: restoreTarget, want: RestoreInspect, steps: []step{
			{"sh -c *", inspectOut("main", restoreHead, false, false)},
		}},
		{name: "secret-like work is not saved", sha: restoreTarget, want: RestoreSaveWork, steps: []step{
			{"sh -c *", inspectOut(restoreBranch, restoreHead, true, false)},
			{"sh -c *", inspectOut(restoreBranch, restoreHead, true, false)},
			{"git -C /workspace status --porcelain", ok("?? .env\n")},
		}},
		{name: "fetch fails", sha: restoreTarget, want: RestoreFetch, steps: []step{
			{"sh -c *", inspectOut(restoreBranch, restoreHead, false, false)},
			{"git -C /workspace cat-file -e " + restoreTarget + "^{commit}", unit.Result{ExitCode: 128}},
			{"git -C /workspace remote set-url origin " + freshURL, ok("")},
			{"git -C /workspace fetch --no-tags --depth=1 origin " + restoreTarget, unit.Result{ExitCode: 128, Stderr: "not our ref"}},
		}},
		{name: "push rejected", sha: restoreTarget, want: RestorePush, committed: true, steps: []step{
			{"sh -c *", inspectOut(restoreBranch, restoreHead, false, false)},
			{"git -C /workspace cat-file -e " + restoreTarget + "^{commit}", ok("")},
			{"git -C /workspace restore --source=" + restoreTarget + " --staged --worktree :/", ok("")},
			{"git -C /workspace diff --cached --quiet", unit.Result{ExitCode: 1}},
			{"git -C /workspace -c user.name=naoki[bot] -c user.email=naoki-bot@example.com commit -m " + restoreMsg, ok("")},
			{"git -C /workspace rev-parse HEAD", ok(restoreNew + "\n")},
			{"git -C /workspace remote set-url origin " + freshURL, ok("")},
			{"git -C /workspace push --set-upstream origin HEAD:" + restoreBranch, unit.Result{ExitCode: 1, Stderr: "rejected (fetch first)"}},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := &orderedEnv{t: t, steps: c.steps}
			res, err := Restore(context.Background(), env, c.sha, RestoreOptions{Message: restoreMsg, RefreshRemoteURL: refresh})
			var re *RestoreError
			if !errors.As(err, &re) || re.Step != c.want {
				t.Fatalf("err = %v, want a RestoreError at %q", err, c.want)
			}
			env.done()
			if res.Committed != c.committed || res.Pushed {
				t.Fatalf("res = %+v", res)
			}
		})
	}
	if _, err := Restore(context.Background(), nil, restoreTarget, RestoreOptions{}); err == nil {
		t.Fatal("nil env must fail")
	}
}
