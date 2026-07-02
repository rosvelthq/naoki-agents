package naokifile

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite fingerprint goldens")

// fullNaokifile mirrors testdata/full.naokifile post-parse: it is the
// canonical struct value used to derive testdata/full.fingerprint. Builds
// here are inline (no parser dependency) so the domain package stays
// format-agnostic.
func fullNaokifile() Naokifile {
	return Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: Image{
			Name:    "naoki/node-dotnet",
			Base:    "alpine:3.20",
			Workdir: "/app",
			Cmd:     []string{"sh"},
			Environment: Environment{
				Arguments: map[string]string{
					"DOTNET_CHANNEL": "8.0",
				},
				Variables: map[string]string{
					"DOTNET_ROOT": "/usr/share/dotnet",
				},
			},
			Build: Script{
				{Kind: ActionRun, Run: "apk add --no-cache bash curl icu-libs libgcc libstdc++"},
				{Kind: ActionRun, Run: "apk add --no-cache nodejs npm"},
				{Kind: ActionRun, Run: "wget https://dot.net/v1/dotnet-install.sh -O dotnet-install.sh\n" +
					"chmod +x dotnet-install.sh\n" +
					"./dotnet-install.sh --channel 8.0 --install-dir /usr/share/dotnet\n" +
					"ln -s /usr/share/dotnet/dotnet /usr/bin/dotnet\n" +
					"rm dotnet-install.sh"},
			},
			Verify: Script{
				{Kind: ActionRun, Run: "dotnet --version"},
				{Kind: ActionRun, Run: "node --version"},
			},
		},
		Workflows: Workflows{
			Environment: Environment{
				CPU:     "1",
				Memory:  "1024Mi",
				Timeout: "30m",
				Variables: map[string]string{
					"NODE_ENV": "production",
				},
			},
			Scripts: map[string]Script{
				SetupScriptName: {
					{Kind: ActionRun, Run: "npm install"},
					{Kind: ActionRun, Run: "npx prisma generate"},
				},
				RunScriptName: {
					{Kind: ActionRun, Run: "npm start"},
				},
				"ARCHIVE": {
					{Kind: ActionRun, Run: "npm run build"},
					{Kind: ActionRun, Run: "tar -czvf app.tar.gz . --exclude=node_modules --exclude=dist"},
				},
			},
		},
	}
}

// minimalNaokifile mirrors testdata/minimal.naokifile post-parse.
func minimalNaokifile() Naokifile {
	return Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: Image{
			Name:    "naoki/minimal",
			Base:    "alpine:3.20",
			Workdir: "/app",
			Build:   Script{{Kind: ActionRun, Run: "apk add --no-cache bash"}},
		},
		Workflows: Workflows{Scripts: map[string]Script{
			SetupScriptName: {{Kind: ActionRun, Run: "true"}},
			RunScriptName:   {{Kind: ActionRun, Run: "true"}},
		}},
	}
}

func TestFingerprint_Golden(t *testing.T) {
	cases := []struct {
		name string
		n    Naokifile
	}{
		{"full", fullNaokifile()},
		{"minimal", minimalNaokifile()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Fingerprint(tc.n)
			goldenPath := filepath.Join("testdata", tc.name+".fingerprint")
			if *update {
				if err := os.WriteFile(goldenPath, []byte(got+"\n"), 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				return
			}
			b, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			want := strings.TrimRight(string(b), "\n")
			if got != want {
				t.Fatalf("fingerprint mismatch\n  got:  %s\n  want: %s", got, want)
			}
		})
	}
}

func TestFingerprint_Deterministic(t *testing.T) {
	n := fullNaokifile()
	a := Fingerprint(n)
	b := Fingerprint(n)
	if a != b {
		t.Fatalf("non-deterministic: %s vs %s", a, b)
	}
}

func TestFingerprint_TagInvariance(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Tag = "completely-different-tag-v999"
	after := Fingerprint(n)
	if before != after {
		t.Fatalf("tag changed fingerprint\n  before: %s\n  after:  %s", before, after)
	}
}

func TestFingerprint_WorkflowsInvariance(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)

	n.Workflows.Scripts[SetupScriptName] = Script{{Kind: ActionRun, Run: "echo new"}}
	if got := Fingerprint(n); got != before {
		t.Fatalf("changing setup script changed fingerprint")
	}

	n.Workflows.Scripts["SEED"] = Script{{Kind: ActionRun, Run: "echo seed"}}
	if got := Fingerprint(n); got != before {
		t.Fatalf("adding custom script changed fingerprint")
	}

	n.Workflows.Environment = Environment{
		CPU:       "8",
		Memory:    "16Gi",
		Timeout:   "1h",
		Variables: map[string]string{"OTHER": "x"},
	}
	if got := Fingerprint(n); got != before {
		t.Fatalf("changing workflows environment changed fingerprint")
	}

	n.Workflows = Workflows{}
	if got := Fingerprint(n); got != before {
		t.Fatalf("clearing workflows changed fingerprint")
	}
}

func TestFingerprint_CompilerSensitivity(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Compiler = "2.0"
	after := Fingerprint(n)
	if before == after {
		t.Fatalf("changing COMPILER did not change fingerprint")
	}
}

func TestFingerprint_BuildStepOrderSensitivity(t *testing.T) {
	n := fullNaokifile()
	if len(n.Image.Build) < 2 {
		t.Fatalf("fixture must have ≥2 build steps")
	}
	before := Fingerprint(n)
	n.Image.Build[0], n.Image.Build[1] = n.Image.Build[1], n.Image.Build[0]
	after := Fingerprint(n)
	if before == after {
		t.Fatalf("swapping build steps did not change fingerprint")
	}
}

func TestFingerprint_BuildStepContentSensitivity(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Image.Build[0].Run += " "
	after := Fingerprint(n)
	if before == after {
		t.Fatalf("one-byte change in build step did not change fingerprint")
	}
}

func TestFingerprint_VerifySensitivity(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Image.Verify = append(n.Image.Verify, Action{Kind: ActionRun, Run: "echo extra"})
	after := Fingerprint(n)
	if before == after {
		t.Fatalf("adding verify step did not change fingerprint")
	}
}

func TestFingerprint_ImageArgsSensitivity(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Image.Environment.Arguments["DOTNET_CHANNEL"] = "9.0"
	if got := Fingerprint(n); got == before {
		t.Fatalf("changing IMAGE.ENVIRONMENT.ARGUMENTS value did not change fingerprint")
	}
}

func TestFingerprint_ImageEnvsSensitivity(t *testing.T) {
	n := fullNaokifile()
	before := Fingerprint(n)
	n.Image.Environment.Variables["NEW_VAR"] = "x"
	if got := Fingerprint(n); got == before {
		t.Fatalf("adding IMAGE.ENVIRONMENT.VARIABLES entry did not change fingerprint")
	}
}

func TestFingerprint_ImageEnvsKeyOrderInvariance(t *testing.T) {
	n := fullNaokifile()
	n.Image.Environment.Variables = map[string]string{"A": "1", "B": "2", "C": "3"}
	before := Fingerprint(n)

	n.Image.Environment.Variables = map[string]string{"C": "3", "B": "2", "A": "1"}
	after := Fingerprint(n)
	if before != after {
		t.Fatalf("IMAGE.ENVIRONMENT.VARIABLES map order changed fingerprint")
	}
}
