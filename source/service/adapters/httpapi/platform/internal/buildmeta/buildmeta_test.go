package buildmeta

import (
	"encoding/json"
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

func TestDefaults(t *testing.T) {
	resetForTest()
	if MetaSignatureStatus() != 404 || MetaSignatureSealed() != "" {
		t.Fatalf("status=%d sealed=%q", MetaSignatureStatus(), MetaSignatureSealed())
	}
	if MetaSignatureField() != 404 {
		t.Fatalf("field=%v", MetaSignatureField())
	}
}

func TestMetaSignatureField_ok(t *testing.T) {
	meta := MetaSignature{
		BuiltAt:    "2026-09-07T12:00:00Z",
		CommitHead: "deadbeef",
		BranchHead: "dev",
		Author:     "マイノル <97069334+MY-RV@users.noreply.github.com>",
		Origin:     "GHA",
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	sealed := Seal(raw)
	setForTest(sealed, 200)
	defer resetForTest()

	if MetaSignatureStatus() != 200 {
		t.Fatalf("status=%d", MetaSignatureStatus())
	}
	if MetaSignatureSealed() != sealed || MetaSignatureField() != sealed {
		t.Fatal("meta signature field mismatch")
	}
	plain, err := Open(MetaSignatureSealed())
	if err != nil {
		t.Fatal(err)
	}
	var got MetaSignature
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatal(err)
	}
	if got.Author != meta.Author || got.CommitHead != meta.CommitHead {
		t.Fatalf("got %+v", got)
	}
}

func TestMetaSignatureField_okButEmpty(t *testing.T) {
	setForTest("", 200)
	defer resetForTest()
	if MetaSignatureField() != 404 {
		t.Fatalf("field=%v want 404", MetaSignatureField())
	}
}

func TestMetaSignatureField_non200(t *testing.T) {
	setForTest("ignored", 0)
	defer resetForTest()
	if MetaSignatureField() != 404 {
		t.Fatalf("field=%v want 404", MetaSignatureField())
	}
}
