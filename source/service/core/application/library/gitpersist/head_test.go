package gitpersist

import (
	"context"
	"testing"

	"naokiagents/service/core/application/unit"
)

const testSHA = "902c910bfeb553777a4a98bb19ac7368c323de65"

func TestHead(t *testing.T) {
	cases := []struct {
		name       string
		res        unit.Result
		wantSHA    string
		wantBranch string
		wantErr    bool
	}{
		{name: "branch", res: unit.Result{Stdout: testSHA + "\nnaoki/exec/t1/1\n"}, wantSHA: testSHA, wantBranch: "naoki/exec/t1/1"},
		{name: "detached", res: unit.Result{Stdout: testSHA + "\nHEAD\n"}, wantSHA: testSHA},
		{name: "no commits yet", res: unit.Result{ExitCode: 128, Stderr: "unknown revision"}, wantErr: true},
		{name: "short sha", res: unit.Result{Stdout: "902c910\nmain\n"}, wantErr: true},
		{name: "empty", res: unit.Result{}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := &scriptedEnv{responses: map[string]unit.Result{"git -C /workspace rev-parse HEAD --abbrev-ref HEAD": tc.res}}
			sha, branch, err := Head(context.Background(), env)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if sha != tc.wantSHA || branch != tc.wantBranch {
				t.Fatalf("got (%q, %q), want (%q, %q)", sha, branch, tc.wantSHA, tc.wantBranch)
			}
		})
	}
	if _, _, err := Head(context.Background(), nil); err == nil {
		t.Fatal("nil env must fail")
	}
}

func TestIsCommitSHA(t *testing.T) {
	for s, want := range map[string]bool{
		testSHA: true,
		"902C910BFEB553777A4A98BB19AC7368C323DE65": false,
		"902c910": false,
		"":        false,
		"g02c910bfeb553777a4a98bb19ac7368c323de65": false,
	} {
		if got := IsCommitSHA(s); got != want {
			t.Errorf("IsCommitSHA(%q) = %v, want %v", s, got, want)
		}
	}
}
