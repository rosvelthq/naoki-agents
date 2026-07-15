package declare

import (
	"reflect"
	"testing"
)

func TestParseEnvExampleKeys(t *testing.T) {
	keys := ParseEnvExampleKeys("# c\nFOO=bar\nexport BAZ=\n", ".")
	if len(keys) != 2 || keys[0].Name != "FOO" {
		t.Fatalf("got %+v", keys)
	}
}

func TestUnion(t *testing.T) {
	got := Union([]Key{
		{Name: "A", AppPath: ".", Source: "a", Tier: 1},
		{Name: "A", AppPath: ".", Source: "b", Tier: 2},
		{Name: "B", AppPath: "apps/web", Source: "a", Tier: 1},
	})
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
}

func TestDiscoverAppPaths(t *testing.T) {
	got := DiscoverAppPaths([]string{"apps/api/.env.example", "apps/web/NAOKIFILE.yml", "README.md"})
	want := []string{"apps/api", "apps/web"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDiscoverDotenvContracts_NestedAndFamily(t *testing.T) {
	got := DiscoverDotenvContracts([]string{
		"README.md",
		".env.example",
		"apps/web/.env",
		"apps/web/.env.local",
		"apps/api/.env.development",
		"node_modules/pkg/.env.example",
		"services/worker/.env.template",
	})
	paths := make([]string, len(got))
	for i, c := range got {
		paths[i] = c.Path
	}
	want := []string{
		".env.example",
		"services/worker/.env.template",
		"apps/api/.env.development",
		"apps/web/.env",
		"apps/web/.env.local",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths=%v want %v", paths, want)
	}
}

func TestParseDotenvContractBody_YAML(t *testing.T) {
	c := DotenvContract{Path: "env.example.yaml", AppPath: ".", Source: "env.example.yaml", Tier: 1}
	keys := ParseDotenvContractBody(c, "DATABASE_URL:\n  nested: x\nAPI_KEY: \"\"\n# c\nversion: 3\n")
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.Name
	}
	// version is lowercase but valid env-ish; nested is skipped as list/indent loss —
	// we accept top-level KEY: after TrimSpace including DATABASE_URL and API_KEY.
	if len(names) < 2 {
		t.Fatalf("got %v", names)
	}
}
