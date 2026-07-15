package variable

import "testing"

func TestParseValueTarget(t *testing.T) {
	if _, err := ParseValueTarget("development"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseValueTarget("staging"); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidName(t *testing.T) {
	if !ValidName("FOO_BAR") {
		t.Fatal("expected valid")
	}
	if ValidName("1FOO") || ValidName("") {
		t.Fatal("expected invalid")
	}
}

func TestSensitiveOneWayShape(t *testing.T) {
	if err := ValidateStoreShape(false, "x", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := ValidateStoreShape(true, "", "secret://x", []byte{1}, "v1"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateStoreShape(true, "leak", "secret://x", []byte{1}, "v1"); err == nil {
		t.Fatal("expected error")
	}
}
