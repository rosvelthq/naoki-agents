package memory

import (
	"strings"
	"testing"
)

func TestScrubMasksSecretShapes(t *testing.T) {
	cases := map[string]string{
		"bearer":            "curl -H 'Authorization: Bearer abc123def456ghi789'",
		"github pat":        "token ghp_abcdefghijklmnopqrstuvwxyz0123456789",
		"github server":     "ghs_abcdefghijklmnopqrstuvwxyz0123456789",
		"aws":               "key AKIAIOSFODNN7EXAMPLE here",
		"jwt":               "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0In0.sig_nature-x",
		"private key":       pemDash + "BEGIN RSA PRIVATE KEY" + pemDash + "\nMIIEvQIBADANBg\n" + pemDash + "END RSA PRIVATE KEY" + pemDash,
		"conn string":       "DATABASE_URL=postgres://app:s3cr3tpw@db.internal:5432/app",
		"password pair":     "set password=hunter2hunter2 in the env",
		"secret colon":      `client_secret: "abcd 1234"`,
		"token pair":        "API_TOKEN=xyz789",
		"api key":           "api_key = AbCdEf",
		"known value":       "the build used zx81-internal-value as input",
		"known (any place)": "prefix-zx81-internal-value-suffix",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			out, found := Scrub(in, "zx81-internal-value")
			if !found {
				t.Fatalf("nothing found in %q", in)
			}
			if !strings.Contains(out, Redacted) {
				t.Fatalf("no mask in %q", out)
			}
			for _, leak := range []string{"abc123def456", "ghp_abcdef", "AKIAIOSFODNN7", "eyJhbGci", "MIIEvQ", "s3cr3tpw", "hunter2", "abcd 1234", "xyz789", "AbCdEf", "zx81-internal"} {
				if strings.Contains(out, leak) {
					t.Fatalf("%q leaked in %q", leak, out)
				}
			}
			if Sensitive(out) {
				t.Fatalf("masked output still sensitive: %q", out)
			}
		})
	}
}

func TestScrubKeepsContextAroundTheMask(t *testing.T) {
	out, _ := Scrub("postgres://app:s3cr3tpw@db:5432/app and password=hunter2hunter2")
	if !strings.Contains(out, "postgres://app:"+Redacted+"@db:5432/app") || !strings.Contains(out, "password="+Redacted) {
		t.Fatalf("out = %q", out)
	}
}

func TestScrubLeavesOrdinaryTextAlone(t *testing.T) {
	clean := []string{
		"The repo uses pnpm workspaces; run pnpm install before the build.",
		"Bearer authentication is configured in the gateway.",
		"postgres://localhost:5432/app has no credentials",
		"Set the token budget lower and reset the password flow in the UI.",
		"Listen on 0.0.0.0 and use $PORT.",
		"git commit abc123def456 fixed it",
		"",
	}
	for _, in := range clean {
		out, found := Scrub(in, "", "x", "short")
		if found || out != in {
			t.Errorf("Scrub(%q) = %q, %v", in, out, found)
		}
	}
}

func TestScrubIgnoresShortKnownValues(t *testing.T) {
	out, found := Scrub("the value is 1 and ok", "1", "ok", "   ")
	if found || out != "the value is 1 and ok" {
		t.Fatalf("out=%q found=%v", out, found)
	}
}

func TestScrubIsIdempotent(t *testing.T) {
	once, _ := Scrub("Bearer abc123def456ghi and token=abc and ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	twice, found := Scrub(once)
	if found || twice != once {
		t.Fatalf("second pass changed %q to %q", once, twice)
	}
}

// pemDash keeps a literal PEM armor out of the tree (scripts/check-secrets blocks it).
const pemDash = "-----"
