package gemini

import "testing"

func TestResolveProfile_Express(t *testing.T) {
	t.Parallel()
	p, err := ResolveProfile(Config{APIKey: "k", BaseURL: "https://aiplatform.googleapis.com"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode != ModeExpress {
		t.Fatalf("mode = %q", p.Mode)
	}
	want := "/v1/publishers/google/models/m:generateContent"
	if got := p.GenerateContentPath("m"); got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
}

func TestResolveProfile_RegionalDerivesHost(t *testing.T) {
	t.Parallel()
	p, err := ResolveProfile(Config{
		Project:  "proj",
		Location: "us-east1",
		// Express host must be replaced for regional.
		BaseURL: "https://aiplatform.googleapis.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode != ModeRegional {
		t.Fatalf("mode = %q", p.Mode)
	}
	if p.BaseURL != "https://us-east1-aiplatform.googleapis.com" {
		t.Fatalf("BaseURL = %q", p.BaseURL)
	}
	want := "/v1/projects/proj/locations/us-east1/publishers/google/models/gemini-3.8-flash:generateContent"
	if got := p.GenerateContentPath("gemini-3.8-flash"); got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
}

func TestResolveProfile_GlobalUsesUnprefixedHost(t *testing.T) {
	t.Parallel()
	p, err := ResolveProfile(Config{
		Project:  "proj",
		Location: "global",
		BaseURL:  "https://aiplatform.googleapis.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode != ModeRegional {
		t.Fatalf("mode = %q", p.Mode)
	}
	if p.BaseURL != "https://aiplatform.googleapis.com" {
		t.Fatalf("BaseURL = %q", p.BaseURL)
	}
	want := "/v1/projects/proj/locations/global/publishers/google/models/gemini-3.8-flash:generateContent"
	if got := p.GenerateContentPath("gemini-3.8-flash"); got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
}

func TestResolveProfile_RegionalKeepsCustomBaseURL(t *testing.T) {
	t.Parallel()
	p, err := ResolveProfile(Config{
		Project:  "proj",
		Location: "us-central1",
		BaseURL:  "https://proxy.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseURL != "https://proxy.example" {
		t.Fatalf("BaseURL = %q", p.BaseURL)
	}
}

func TestResolveProfile_PartialRegionalRejected(t *testing.T) {
	t.Parallel()
	if _, err := ResolveProfile(Config{Project: "only"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ResolveProfile(Config{Location: "us-east1"}); err == nil {
		t.Fatal("expected error")
	}
}
