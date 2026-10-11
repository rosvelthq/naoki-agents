package library

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestPorcelainDirtySummary(t *testing.T) {
	porcelain := " M pkg/a.go\n?? pkg/b.go\nRM old.go -> new.go\n"
	dirty, paths := PorcelainDirtySummary(porcelain)
	if dirty != 3 {
		t.Fatalf("dirtyFiles = %d, want 3", dirty)
	}
	want := []string{"pkg/a.go", "pkg/b.go", "new.go"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %#v, want %#v", paths, want)
	}
}

func TestPorcelainDirtySummary_capsPaths(t *testing.T) {
	var lines []string
	for i := 0; i < 25; i++ {
		lines = append(lines, fmt.Sprintf(" M file%d.go", i))
	}
	porcelain := strings.Join(lines, "\n")
	dirty, paths := PorcelainDirtySummary(porcelain)
	if dirty != 25 {
		t.Fatalf("dirtyFiles = %d, want 25", dirty)
	}
	if len(paths) != maxDirtyPathsLogged {
		t.Fatalf("len(paths) = %d, want %d", len(paths), maxDirtyPathsLogged)
	}
}
