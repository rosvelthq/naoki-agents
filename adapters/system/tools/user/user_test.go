package user

import (
	"bytes"
	"strings"
	"testing"
)

// ── ask_user ──────────────────────────────────────────────────────────────────

func TestAskUser_ReturnsAnswer(t *testing.T) {
	stdin := strings.NewReader("yes\n")
	stderr := &bytes.Buffer{}
	fn := makeAskUser(stdin, stderr)

	res := fn(map[string]interface{}{"question": "Continue?"})
	if !res.Success {
		t.Fatalf("ask_user failed: %s", res.Output)
	}
	if res.Output != "yes" {
		t.Errorf("got %q, want %q", res.Output, "yes")
	}
}

func TestAskUser_EmptyResponse(t *testing.T) {
	stdin := strings.NewReader("\n")
	stderr := &bytes.Buffer{}
	fn := makeAskUser(stdin, stderr)

	res := fn(map[string]interface{}{"question": "Proceed?"})
	if !res.Success {
		t.Fatalf("ask_user failed: %s", res.Output)
	}
	if res.Output != "(no response)" {
		t.Errorf("got %q, want (no response)", res.Output)
	}
}

func TestAskUser_MissingQuestion(t *testing.T) {
	stdin := strings.NewReader("")
	stderr := &bytes.Buffer{}
	fn := makeAskUser(stdin, stderr)

	res := fn(map[string]interface{}{})
	if res.Success {
		t.Fatal("expected failure when question is missing")
	}
}

func TestAskUser_StdinClosed(t *testing.T) {
	stdin := strings.NewReader("") // EOF immediately
	stderr := &bytes.Buffer{}
	fn := makeAskUser(stdin, stderr)

	res := fn(map[string]interface{}{"question": "Are you sure?"})
	if res.Success {
		t.Fatal("expected failure when stdin is closed")
	}
}

func TestAskUser_WritesQuestionToStderr(t *testing.T) {
	stdin := strings.NewReader("answer\n")
	stderr := &bytes.Buffer{}
	fn := makeAskUser(stdin, stderr)

	fn(map[string]interface{}{"question": "What should I do?"})
	if !strings.Contains(stderr.String(), "What should I do?") {
		t.Errorf("stderr did not contain the question: %q", stderr.String())
	}
}

// ── show_diff ─────────────────────────────────────────────────────────────────

func TestShowDiff_NoDifferences(t *testing.T) {
	res := showDiff(map[string]interface{}{
		"original": "hello\n",
		"modified": "hello\n",
	})
	if !res.Success {
		t.Fatalf("show_diff failed: %s", res.Output)
	}
	if res.Output != "no differences" {
		t.Errorf("got %q, want %q", res.Output, "no differences")
	}
}

func TestShowDiff_ProducesDiff(t *testing.T) {
	res := showDiff(map[string]interface{}{
		"original": "line1\nline2\n",
		"modified": "line1\nlineX\n",
		"filename": "test.txt",
	})
	if !res.Success {
		t.Fatalf("show_diff failed: %s", res.Output)
	}
	if !strings.Contains(res.Output, "-line2") {
		t.Errorf("diff output missing removal: %q", res.Output)
	}
	if !strings.Contains(res.Output, "+lineX") {
		t.Errorf("diff output missing addition: %q", res.Output)
	}
	if !strings.Contains(res.Output, "test.txt") {
		t.Errorf("diff output missing filename header: %q", res.Output)
	}
}

func TestShowDiff_MissingOriginal(t *testing.T) {
	res := showDiff(map[string]interface{}{
		"modified": "something",
	})
	// original defaults to "", so this produces a diff — not a failure.
	if !res.Success {
		t.Fatalf("unexpected failure: %s", res.Output)
	}
}

// ── present_plan ──────────────────────────────────────────────────────────────

func TestPresentPlan_Approved(t *testing.T) {
	for _, input := range []string{"yes\n", "y\n", "approve\n", "ok\n"} {
		stdin := strings.NewReader(input)
		stderr := &bytes.Buffer{}
		fn := makePresentPlan(stdin, stderr)

		res := fn(map[string]interface{}{"steps": "1. Do A\n2. Do B"})
		if !res.Success {
			t.Fatalf("present_plan failed for input %q: %s", input, res.Output)
		}
		if res.Output != "approved" {
			t.Errorf("input %q: got %q, want %q", input, res.Output, "approved")
		}
	}
}

func TestPresentPlan_Rejected(t *testing.T) {
	for _, input := range []string{"no\n", "n\n", "reject\n", "cancel\n"} {
		stdin := strings.NewReader(input)
		stderr := &bytes.Buffer{}
		fn := makePresentPlan(stdin, stderr)

		res := fn(map[string]interface{}{"steps": "1. Delete everything"})
		if !res.Success {
			t.Fatalf("present_plan failed for input %q: %s", input, res.Output)
		}
		if !strings.HasPrefix(res.Output, "rejected") {
			t.Errorf("input %q: got %q, want rejection", input, res.Output)
		}
	}
}

func TestPresentPlan_FeedbackPassthrough(t *testing.T) {
	stdin := strings.NewReader("skip step 2\n")
	stderr := &bytes.Buffer{}
	fn := makePresentPlan(stdin, stderr)

	res := fn(map[string]interface{}{"steps": "1. Do A\n2. Do B"})
	if !res.Success {
		t.Fatalf("present_plan failed: %s", res.Output)
	}
	if !strings.Contains(res.Output, "skip step 2") {
		t.Errorf("feedback not included in output: %q", res.Output)
	}
}

func TestPresentPlan_MissingSteps(t *testing.T) {
	stdin := strings.NewReader("yes\n")
	stderr := &bytes.Buffer{}
	fn := makePresentPlan(stdin, stderr)

	res := fn(map[string]interface{}{})
	if res.Success {
		t.Fatal("expected failure when steps is missing")
	}
}

func TestPresentPlan_WithContext(t *testing.T) {
	stdin := strings.NewReader("yes\n")
	stderr := &bytes.Buffer{}
	fn := makePresentPlan(stdin, stderr)

	fn(map[string]interface{}{
		"steps":   "1. Refactor handlers",
		"context": "Goal: improve readability",
	})
	if !strings.Contains(stderr.String(), "Goal: improve readability") {
		t.Errorf("stderr missing context: %q", stderr.String())
	}
}

func TestPresentPlan_EmptyResponseApprovesImplicitly(t *testing.T) {
	stdin := strings.NewReader("\n")
	stderr := &bytes.Buffer{}
	fn := makePresentPlan(stdin, stderr)

	res := fn(map[string]interface{}{"steps": "1. Do something"})
	if !res.Success {
		t.Fatalf("present_plan failed: %s", res.Output)
	}
	if res.Output != "approved" {
		t.Errorf("got %q, want %q", res.Output, "approved")
	}
}
