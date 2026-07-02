package naokifile

import (
	"strings"
	"testing"
)

func validFixture() Naokifile {
	return Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: Image{
			Name:    "naoki/x",
			Base:    "alpine:3.20",
			Workdir: "/app",
			Cmd:     []string{"sh"},
			Build:   Script{{Kind: ActionRun, Run: "apk add --no-cache bash"}},
			Verify:  Script{{Kind: ActionRun, Run: "bash --version"}},
		},
		Workflows: Workflows{
			Scripts: map[string]Script{
				SetupScriptName: {{Kind: ActionRun, Run: "echo ready"}},
				RunScriptName:   {{Kind: ActionRun, Run: "echo run"}},
			},
		},
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(*Naokifile)
		wantErr  bool
		wantSubs []string
	}{
		{
			name:    "valid",
			mutate:  func(*Naokifile) {},
			wantErr: false,
		},
		{
			name:     "missing COMPILER",
			mutate:   func(n *Naokifile) { n.Compiler = "" },
			wantErr:  true,
			wantSubs: []string{"COMPILER"},
		},
		{
			name:     "missing IMAGE.NAME",
			mutate:   func(n *Naokifile) { n.Image.Name = "" },
			wantErr:  true,
			wantSubs: []string{"IMAGE.NAME"},
		},
		{
			name:     "whitespace-only IMAGE.NAME",
			mutate:   func(n *Naokifile) { n.Image.Name = "   " },
			wantErr:  true,
			wantSubs: []string{"IMAGE.NAME"},
		},
		{
			name:     "missing IMAGE.BASE",
			mutate:   func(n *Naokifile) { n.Image.Base = "" },
			wantErr:  true,
			wantSubs: []string{"IMAGE.BASE"},
		},
		{
			name:     "empty BUILD",
			mutate:   func(n *Naokifile) { n.Image.Build = nil },
			wantErr:  true,
			wantSubs: []string{"IMAGE.BUILD"},
		},
		{
			name: "empty RUN body in build",
			mutate: func(n *Naokifile) {
				n.Image.Build = Script{{Kind: ActionRun, Run: "   "}}
			},
			wantErr:  true,
			wantSubs: []string{"IMAGE.BUILD[0].RUN"},
		},
		{
			name: "empty RUN body in verify",
			mutate: func(n *Naokifile) {
				n.Image.Verify = Script{{Kind: ActionRun, Run: ""}}
			},
			wantErr:  true,
			wantSubs: []string{"IMAGE.VERIFY[0].RUN"},
		},
		{
			name: "missing setup script",
			mutate: func(n *Naokifile) {
				n.Workflows.Scripts = map[string]Script{
					RunScriptName: {{Kind: ActionRun, Run: "echo run"}},
				}
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.SCRIPTS.SETUP"},
		},
		{
			name: "empty RUN body in setup",
			mutate: func(n *Naokifile) {
				n.Workflows.Scripts = map[string]Script{
					SetupScriptName: {{Kind: ActionRun, Run: "  \t  "}},
				}
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.SCRIPTS.SETUP[0].RUN"},
		},
		{
			name: "custom script with no steps",
			mutate: func(n *Naokifile) {
				n.Workflows.Scripts["ARCHIVE"] = Script{}
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.SCRIPTS.ARCHIVE"},
		},
		{
			name: "invalid script name",
			mutate: func(n *Naokifile) {
				n.Workflows.Scripts["bad name!"] = Script{{Kind: ActionRun, Run: "echo"}}
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.SCRIPTS key"},
		},
		{
			name:     "relative WORKDIR",
			mutate:   func(n *Naokifile) { n.Image.Workdir = "app" },
			wantErr:  true,
			wantSubs: []string{"IMAGE.WORKDIR"},
		},
		{
			name:     "missing WORKDIR",
			mutate:   func(n *Naokifile) { n.Image.Workdir = "" },
			wantErr:  true,
			wantSubs: []string{"IMAGE.WORKDIR is required"},
		},
		{
			name:     "missing TAG",
			mutate:   func(n *Naokifile) { n.Tag = "" },
			wantErr:  true,
			wantSubs: []string{"TAG is required"},
		},
		{
			name:     "invalid TAG chars",
			mutate:   func(n *Naokifile) { n.Tag = "not valid!" },
			wantErr:  true,
			wantSubs: []string{"TAG"},
		},
		{
			name: "empty CMD entry",
			mutate: func(n *Naokifile) {
				n.Image.Cmd = []string{"sh", ""}
			},
			wantErr:  true,
			wantSubs: []string{"IMAGE.CMD[1]"},
		},
		{
			name: "bad IMAGE.ARGS key",
			mutate: func(n *Naokifile) {
				n.Image.Environment.Arguments = map[string]string{"3FOO": "bar"}
			},
			wantErr:  true,
			wantSubs: []string{"IMAGE.ENVIRONMENT.ARGUMENTS key"},
		},
		{
			name: "bad IMAGE.ENVS key",
			mutate: func(n *Naokifile) {
				n.Image.Environment.Variables = map[string]string{"FOO BAR": "x"}
			},
			wantErr:  true,
			wantSubs: []string{"IMAGE.ENVIRONMENT.VARIABLES key"},
		},
		{
			name: "bad WORKFLOWS.ENVIRONMENT.TIMEOUT",
			mutate: func(n *Naokifile) {
				n.Workflows.Environment.Timeout = "not-a-duration"
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.ENVIRONMENT.TIMEOUT"},
		},
		{
			name: "valid WORKFLOWS.ENVIRONMENT.TIMEOUT",
			mutate: func(n *Naokifile) {
				n.Workflows.Environment.Timeout = "30m"
			},
			wantErr: false,
		},
		{
			name: "bad WORKFLOWS.ENVIRONMENT.VARIABLES key",
			mutate: func(n *Naokifile) {
				n.Workflows.Environment.Variables = map[string]string{"bad-name": "x"}
			},
			wantErr:  true,
			wantSubs: []string{"WORKFLOWS.ENVIRONMENT.VARIABLES key"},
		},
		{
			name: "multiple errors aggregated",
			mutate: func(n *Naokifile) {
				n.Compiler = ""
				n.Image.Name = ""
				n.Image.Base = ""
				n.Image.Workdir = "rel"
				n.Tag = "bad tag"
			},
			wantErr:  true,
			wantSubs: []string{"COMPILER", "IMAGE.NAME", "IMAGE.BASE", "IMAGE.WORKDIR", "TAG"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := validFixture()
			tc.mutate(&n)
			err := Validate(n)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				for _, sub := range tc.wantSubs {
					if !strings.Contains(err.Error(), sub) {
						t.Fatalf("error %q missing substring %q", err.Error(), sub)
					}
				}
			} else if err != nil {
				t.Fatalf("expected nil, got %v", err)
			}
		})
	}
}

func TestValidate_FullFixturePasses(t *testing.T) {
	if err := Validate(fullNaokifile()); err != nil {
		t.Fatalf("full fixture should validate, got %v", err)
	}
}

func TestLint(t *testing.T) {
	cases := []struct {
		name     string
		input    Naokifile
		wantPath string
		wantLen  int
	}{
		{
			name: "npm install in BUILD warns",
			input: func() Naokifile {
				n := validFixture()
				n.Image.Build = append(n.Image.Build, Action{Kind: ActionRun, Run: "npm install"})
				return n
			}(),
			wantPath: "IMAGE.BUILD[1].RUN",
			wantLen:  1,
		},
		{
			name: "yarn ci in BUILD warns",
			input: func() Naokifile {
				n := validFixture()
				n.Image.Build = Script{{Kind: ActionRun, Run: "yarn ci --frozen-lockfile"}}
				return n
			}(),
			wantPath: "IMAGE.BUILD[0].RUN",
			wantLen:  1,
		},
		{
			name: "apt-get install in setup warns",
			input: func() Naokifile {
				n := validFixture()
				n.Workflows.Scripts[SetupScriptName] = Script{{Kind: ActionRun, Run: "apt-get install -y curl"}}
				return n
			}(),
			wantPath: "WORKFLOWS.SCRIPTS.SETUP[0].RUN",
			wantLen:  1,
		},
		{
			name: "apk add in custom script warns",
			input: func() Naokifile {
				n := validFixture()
				n.Workflows.Scripts["SEED"] = Script{{Kind: ActionRun, Run: "apk add bash"}}
				return n
			}(),
			wantPath: "WORKFLOWS.SCRIPTS.SEED[0].RUN",
			wantLen:  1,
		},
		{
			name:    "valid fixture: no warnings",
			input:   validFixture(),
			wantLen: 0,
		},
		{
			name: "multi-line RUN: only first line considered",
			input: func() Naokifile {
				n := validFixture()
				n.Image.Build = Script{{Kind: ActionRun, Run: "echo bootstrap\nnpm install"}}
				return n
			}(),
			wantLen: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := Lint(tc.input)
			if len(ws) != tc.wantLen {
				t.Fatalf("want %d warnings, got %d (%v)", tc.wantLen, len(ws), ws)
			}
			if tc.wantLen > 0 && ws[0].Path != tc.wantPath {
				t.Fatalf("want path %q, got %q", tc.wantPath, ws[0].Path)
			}
		})
	}
}

func TestLint_AndChain(t *testing.T) {
	cases := []struct {
		name    string
		run     string
		wantLen int
	}{
		{"apt update+install allowed", "apt-get update && apt-get install -y curl", 0},
		{"apt update+install+cleanup allowed", "apt-get update && apt-get install -y --no-install-recommends git && rm -rf /var/lib/apt/lists/*", 0},
		{"apk update+add allowed", "apk update && apk add --no-cache git", 0},
		{"single command no warn", "apk add --no-cache git", 0},
		{"npm chain warns", "npm install && npm run build", 1},
		{"cd && make warns", "cd /src && make", 1},
		{"semicolon chain warns", "npm install; npm run build", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := validFixture()
			n.Image.Build = Script{{Kind: ActionRun, Run: tc.run}}
			ws := Lint(n)
			got := 0
			for _, w := range ws {
				if strings.Contains(w.Message, "chain commands") {
					got++
				}
			}
			if got != tc.wantLen {
				t.Fatalf("want %d chain warnings, got %d (%v)", tc.wantLen, got, ws)
			}
		})
	}
}

func TestLint_AndChainInScript(t *testing.T) {
	n := validFixture()
	n.Workflows.Scripts[SetupScriptName] = Script{{Kind: ActionRun, Run: "npm install && npm run build"}}
	ws := Lint(n)
	found := false
	for _, w := range ws {
		if strings.Contains(w.Path, "WORKFLOWS.SCRIPTS.SETUP[0].RUN") &&
			strings.Contains(w.Message, "chain commands") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected chain warning in WORKFLOWS.SCRIPTS, got %v", ws)
	}
}

func TestLint_NeverFails(t *testing.T) {
	ws := Lint(Naokifile{})
	if len(ws) != 0 {
		t.Fatalf("expected no warnings on zero-value, got %v", ws)
	}
}
