package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseArgs_domain(t *testing.T) {
	sig, domain, err := parseArgs([]string{"api.stg.rosvelt.com"})
	if err != nil || sig != "" || domain != "api.stg.rosvelt.com" {
		t.Fatalf("sig=%q domain=%q err=%v", sig, domain, err)
	}
}

func TestParseArgs_signatureFlag(t *testing.T) {
	sig, domain, err := parseArgs([]string{"--signature", "abc=="})
	if err != nil || sig != "abc==" || domain != "" {
		t.Fatalf("sig=%q domain=%q err=%v", sig, domain, err)
	}
}

func TestHealthzURL(t *testing.T) {
	got, err := healthzURL("api.stg.rosvelt.com")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://api.stg.rosvelt.com/healthz?meta=signature" {
		t.Fatalf("got %q", got)
	}
	got, err = healthzURL("http://127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "meta=signature") || !strings.HasPrefix(got, "http://127.0.0.1:8080/healthz") {
		t.Fatalf("got %q", got)
	}
}

func TestOpen_roundTrip(t *testing.T) {
	in := []byte(`{"author":"Minor <m@x.com>","origin":"GHA"}`)
	out := make([]byte, len(in))
	key := []byte(obfuscationKey)
	for i, b := range in {
		out[i] = b ^ key[i%len(key)]
	}
	sig := base64.StdEncoding.EncodeToString(out)

	plain, err := open(sig)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatal(err)
	}
	if got["author"] != "Minor <m@x.com>" {
		t.Fatalf("got %#v", got)
	}
}
