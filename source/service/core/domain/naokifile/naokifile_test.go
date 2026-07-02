package naokifile

import (
	"reflect"
	"testing"
)

func TestZeroValueIsDeepEqual(t *testing.T) {
	var a, b Naokifile
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("zero-value Naokifile should DeepEqual itself")
	}
	if a.Image.Name != "" || len(a.Image.Cmd) != 0 || len(a.Image.Build) != 0 {
		t.Fatalf("zero-value should have empty fields, got %#v", a)
	}
}

func TestPopulatedRoundtripsByValue(t *testing.T) {
	n := Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: Image{
			Name:    "naoki-runtime",
			Base:    "alpine:3.20",
			Workdir: "/workspace",
			Cmd:     []string{"/bin/bash"},
			Environment: Environment{
				Arguments: map[string]string{"DOTNET_CHANNEL": "8.0"},
				Variables: map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
			},
			Build:  Script{{Kind: ActionRun, Run: "apk add --no-cache bash"}},
			Verify: Script{{Kind: ActionRun, Run: "bash --version"}},
		},
		Workflows: Workflows{
			Environment: Environment{
				CPU:       "1",
				Memory:    "1024Mi",
				Timeout:   "30m",
				Variables: map[string]string{"NODE_ENV": "production"},
			},
			Scripts: map[string]Script{
				SetupScriptName: {{Kind: ActionRun, Run: "npm ci"}},
				RunScriptName:   {{Kind: ActionRun, Run: "npm start"}},
			},
		},
	}

	if got := n.Image.Build[0].Run; got != "apk add --no-cache bash" {
		t.Fatalf("build step not preserved: %q", got)
	}
	if got := n.Workflows.Scripts[SetupScriptName][0].Run; got != "npm ci" {
		t.Fatalf("setup step not preserved: %q", got)
	}
	if got := n.Image.Environment.Arguments["DOTNET_CHANNEL"]; got != "8.0" {
		t.Fatalf("image arg not preserved: %q", got)
	}
	if len(n.Image.Cmd) != 1 || n.Image.Cmd[0] != "/bin/bash" {
		t.Fatalf("cmd not preserved: %#v", n.Image.Cmd)
	}
}
