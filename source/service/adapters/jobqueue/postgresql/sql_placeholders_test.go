package postgresql

import "testing"

func TestUUIDINPlaceholders_Empty(t *testing.T) {
	clause, args := uuidINPlaceholders(nil)
	if clause != "" || args != nil {
		t.Fatalf("got clause=%q args=%v, want empty", clause, args)
	}
}

func TestUUIDINPlaceholders_BuildsClause(t *testing.T) {
	clause, args := uuidINPlaceholders([]string{"a", "b", "c"})
	if clause != "$1,$2,$3" {
		t.Fatalf("clause = %q, want $1,$2,$3", clause)
	}
	if len(args) != 3 || args[0] != "a" || args[1] != "b" || args[2] != "c" {
		t.Fatalf("args = %v", args)
	}
}
