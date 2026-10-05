package messageid_test

import (
	"testing"

	"naokiagents/service/core/application/library/messageid"
)

func TestNewReturnsUUIDv7(t *testing.T) {
	id, err := messageid.New()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 36 || id[14] != '7' || (id[19] != '8' && id[19] != '9' && id[19] != 'a' && id[19] != 'b') {
		t.Fatalf("New() = %q, want UUIDv7", id)
	}
}
