package ecosystem

import (
	"reflect"
	"testing"
)

func TestRuntimeEnvCodec(t *testing.T) {
	for _, value := range []string{"", "plain", "'", "''", "'\n'", "\n", "\\'\n$() `false`\n", "é日本語"} {
		env := map[string]string{"VALUE": value}
		data, err := RuntimeEnvContents([]string{"VALUE"}, env)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseRuntimeEnv(data)
		if err != nil || !reflect.DeepEqual(got, env) {
			t.Fatalf("roundtrip %q: %v %v", data, got, err)
		}
	}
	for _, raw := range []string{"A=$(true)\n", "A='x'; true\n", "1A='x'\n", "A='x'", "A='\x00'\n", "A='unterminated"} {
		if _, err := ParseRuntimeEnv([]byte(raw)); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
