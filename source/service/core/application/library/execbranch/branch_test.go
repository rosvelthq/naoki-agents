package execbranch

import "testing"

func TestName(t *testing.T) {
	if got := Name("abc-123"); got != "naoki/exec/abc-123/1" {
		t.Fatalf("Name = %q", got)
	}
}

func TestSplitFullName(t *testing.T) {
	owner, name, err := SplitFullName("acme/app")
	if err != nil || owner != "acme" || name != "app" {
		t.Fatalf("got %q %q %v", owner, name, err)
	}
	if _, _, err := SplitFullName("bad"); err == nil {
		t.Fatal("expected error")
	}
}
