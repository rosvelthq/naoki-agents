package buildmeta

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestSealOpen_roundTrip(t *testing.T) {
	in := []byte(`{"commit-head":"abc","origin":"GHA"}`)
	sig := Seal(in)
	out, err := Open(sig)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(in) {
		t.Fatalf("got %q want %q", out, in)
	}
}

func TestSnapshot_sealStable(t *testing.T) {
	BuiltAt = "2026-09-07T12:00:00Z"
	CommitHead = "deadbeef"
	BranchHead = "dev"
	Author = base64.StdEncoding.EncodeToString([]byte("Minor <minor@example.com>"))
	Origin = "GHA"
	DirtyWorktree = "true"
	processStartedAt = "2026-09-08T01:00:00Z"

	raw1, err := json.Marshal(Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := json.Marshal(Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if string(raw1) != string(raw2) {
		t.Fatalf("snapshot not stable:\n%s\n%s", raw1, raw2)
	}

	sig := Seal(raw1)
	plain, err := Open(sig)
	if err != nil {
		t.Fatal(err)
	}
	var got Meta
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatal(err)
	}
	if got.CommitHead != "deadbeef" || got.Origin != "GHA" || !got.DirtyWorktree {
		t.Fatalf("unexpected meta: %+v", got)
	}
	if got.ProcessStartedAt != "2026-09-08T01:00:00Z" || got.BuiltAt != "2026-09-07T12:00:00Z" {
		t.Fatalf("unexpected times: %+v", got)
	}
	if got.BranchHead != "dev" || got.Author != "Minor <minor@example.com>" {
		t.Fatalf("unexpected identity: %+v", got)
	}
	if !strings.Contains(string(raw1), `"dirty-worktree":true`) {
		t.Fatalf("expected kebab-case dirty-worktree in %s", raw1)
	}
	if !strings.Contains(string(raw1), `"process-started-at"`) {
		t.Fatalf("expected process-started-at in %s", raw1)
	}
}

func TestDecodeAuthor_legacyPlain(t *testing.T) {
	got := decodeAuthor("マイノル/user@example.com")
	if got != "マイノル/user@example.com" {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeAuthor_base64Display(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString([]byte("マイノル <97069334+MY-RV@users.noreply.github.com>"))
	got := decodeAuthor(enc)
	want := "マイノル <97069334+MY-RV@users.noreply.github.com>"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSnapshot_dirtyWorktreeFalseWhenUnset(t *testing.T) {
	DirtyWorktree = ""
	Origin = "box"
	if Snapshot().DirtyWorktree {
		t.Fatal("expected dirty-worktree false when unset")
	}
}

func TestSnapshot_originUnknownWhenUnset(t *testing.T) {
	Origin = ""
	if got := Snapshot().Origin; got != "unknown" {
		t.Fatalf("origin=%q want unknown", got)
	}
}
