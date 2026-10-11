package naokifileconfighash

import "testing"

func TestHashIsDeterministicAcrossInputOrder(t *testing.T) {
	t.Parallel()

	first := Hash([]Marker{
		{Name: "DATABASE_URL", Version: "4"},
		{Name: "API_KEY", Version: "2"},
	})
	second := Hash([]Marker{
		{Name: "API_KEY", Version: "2"},
		{Name: "DATABASE_URL", Version: "4"},
	})

	if first != second {
		t.Fatalf("Hash order mismatch: %q != %q", first, second)
	}
}

func TestHashChangesWithMarkerVersion(t *testing.T) {
	t.Parallel()

	before := Hash([]Marker{{Name: "API_KEY", Version: "2"}})
	after := Hash([]Marker{{Name: "API_KEY", Version: "3"}})

	if before == after {
		t.Fatal("Hash did not change after marker version changed")
	}
}
