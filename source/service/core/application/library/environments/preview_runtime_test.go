package environments

import (
	"testing"
)

func TestApplyPreviewRuntimeEnv(t *testing.T) {
	env := map[string]string{"FOO": "bar"}
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	ApplyPreviewRuntimeEnv(env, PreviewRuntimeInput{
		EnvironmentID:     id,
		HostPort:          10001,
		EnvironmentDomain: "localhost",
		PublicBaseURL:     "https://127.0.0.1:8080",
	})
	want := "https://10001--" + id + ".environments.localhost:8080"
	if env["NAOKI_APP_URL"] != want {
		t.Fatalf("NAOKI_APP_URL = %q, want %q", env["NAOKI_APP_URL"], want)
	}
	if env["HOSTNAME"] != "0.0.0.0" {
		t.Fatalf("HOSTNAME = %q", env["HOSTNAME"])
	}
}
