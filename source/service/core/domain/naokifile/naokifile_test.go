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
	if a.Image.Name != "" || len(a.Image.Cmd) != 0 || len(a.Image.Build.Steps) != 0 {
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
			Args:    map[string]string{"DOTNET_CHANNEL": "8.0"},
			Envs:    map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
			Build:   Build{Steps: []Step{{Run: "apk add --no-cache bash"}}},
			Verify:  Verify{Steps: []Step{{Run: "bash --version"}}},
		},
		Workflows: Workflows{
			Runtime: Runtime{
				CPU:     "1",
				Memory:  "1024Mi",
				Timeout: "30m",
				Envs:    map[string]string{"NODE_ENV": "production"},
				Secrets: map[string]string{"GITHUB_TOKEN": "secret://naoki/github-token"},
			},
			Scripts: map[string]Script{
				SetupScriptName: {Steps: []Step{{Run: "npm ci"}}},
			},
		},
	}

	if got := n.Image.Build.Steps[0].Run; got != "apk add --no-cache bash" {
		t.Fatalf("build step not preserved: %q", got)
	}
	if got := n.Workflows.Scripts[SetupScriptName].Steps[0].Run; got != "npm ci" {
		t.Fatalf("setup step not preserved: %q", got)
	}
	if got := n.Workflows.Runtime.Secrets["GITHUB_TOKEN"]; got != "secret://naoki/github-token" {
		t.Fatalf("secret reference not preserved: %q", got)
	}
	if got := n.Image.Args["DOTNET_CHANNEL"]; got != "8.0" {
		t.Fatalf("image arg not preserved: %q", got)
	}
	if len(n.Image.Cmd) != 1 || n.Image.Cmd[0] != "/bin/bash" {
		t.Fatalf("cmd not preserved: %#v", n.Image.Cmd)
	}
}
