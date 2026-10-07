package lesson_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"naokiagents/service/core/application/library/memory/lesson"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/naokifile"
)

func run(cmd string) naokifile.Action { return naokifile.Action{Kind: naokifile.ActionRun, Run: cmd} }

func sample() naokifile.Naokifile {
	return naokifile.Naokifile{
		Image: naokifile.Image{
			Base:  "debian:bookworm-slim",
			Ports: []string{"3000"},
			Build: naokifile.Script{run("apt-get update && apt-get install -y curl nodejs")},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			"SETUP": {run("npm ci")},
			"RUN":   {run("npm run dev -- --host 0.0.0.0")},
		}},
	}
}

func TestSuccessBody(t *testing.T) {
	n := lesson.Success(sample(), []string{"smoke: nothing\nlistened", "build: curl missing", "a", "fourth-one"})
	if n.Title != "How this repository runs" {
		t.Fatalf("title = %q", n.Title)
	}
	want := []string{
		"BASE: debian:bookworm-slim", "PORTS: 3000",
		"IMAGE.BUILD:", "- apt-get update && apt-get install -y curl nodejs",
		"SETUP:", "- npm ci", "RUN:", "- npm run dev -- --host 0.0.0.0",
		"Fixed along the way:", "- smoke: nothing listened", "- build: curl missing", "- a",
	}
	for _, w := range want {
		if !strings.Contains(n.Body, w) {
			t.Fatalf("missing %q in:\n%s", w, n.Body)
		}
	}
	if strings.Contains(n.Body, "fourth-one") {
		t.Fatalf("more than 3 failures kept:\n%s", n.Body)
	}
	if strings.Index(n.Body, "smoke:") > strings.Index(n.Body, "build: curl") {
		t.Fatal("failures must keep the order given (most recent first)")
	}
}

func TestSuccessWithoutFailuresHasNoFixedSection(t *testing.T) {
	if n := lesson.Success(sample(), nil); strings.Contains(n.Body, "Fixed along the way") {
		t.Fatalf("body:\n%s", n.Body)
	}
}

func TestFailureBody(t *testing.T) {
	var fails []string
	for i := 0; i < 8; i++ {
		fails = append(fails, fmt.Sprintf("smoke: attempt %d", i))
	}
	n := lesson.Failure(fails)
	if n.Title != "What did not work here" {
		t.Fatalf("title = %q", n.Title)
	}
	if got := strings.Count(n.Body, "- smoke:"); got != 5 {
		t.Fatalf("failures kept = %d, want 5:\n%s", got, n.Body)
	}
	if empty := lesson.Failure(nil); strings.TrimSpace(empty.Body) == "" {
		t.Fatal("a failure lesson must have a body")
	}
}

func TestBodyNeverExceedsTheNoteLimit(t *testing.T) {
	nf := sample()
	for i := 0; i < 80; i++ {
		nf.Workflows.Scripts["SETUP"] = append(nf.Workflows.Scripts["SETUP"], run(strings.Repeat("é", 300)))
	}
	n := lesson.Success(nf, []string{strings.Repeat("x", 900)})
	if utf8.RuneCountInString(n.Body) > memory.BodyMax {
		t.Fatalf("body has %d runes", utf8.RuneCountInString(n.Body))
	}
	if !utf8.ValidString(n.Body) {
		t.Fatal("invalid utf-8")
	}
}

func TestAnchorIsTheShaOfTheFile(t *testing.T) {
	if lesson.Anchor(nil) != "" {
		t.Fatal("no file, no anchor")
	}
	a, b := lesson.Anchor([]byte("x")), lesson.Anchor([]byte("y"))
	if len(a) != 64 || a == b {
		t.Fatalf("anchors %q %q", a, b)
	}
}
