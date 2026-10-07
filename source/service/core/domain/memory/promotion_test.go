package memory

import (
	"strings"
	"testing"
)

func TestProposalSourceKeyIgnoresOrderAndDuplicates(t *testing.T) {
	a := ProposalSourceKey([]string{"vite", "node", "react"})
	b := ProposalSourceKey([]string{"react", " node", "vite", "node"})
	if a != b {
		t.Fatalf("%s != %s", a, b)
	}
	if !strings.HasPrefix(a, ProposalKeyPrefix) || len(a) != len(ProposalKeyPrefix)+16 || !IsProposalKey(a) {
		t.Fatalf("key = %q", a)
	}
	if a == ProposalSourceKey([]string{"node", "vite"}) {
		t.Fatal("different tag sets share a key")
	}
	if IsProposalKey("platform/x.md") || IsProposalKey(ProposalKeyPrefix) {
		t.Fatal("not proposal keys")
	}
}

func TestSourceLeak(t *testing.T) {
	names := []string{"Acme-Corp/shop-web", "Acme Corp", "acme-corp", "xy/next"}
	tags := []string{"node", "next"}
	cases := []struct {
		name, text string
		leak       bool
	}{
		{"generic recipe", "Bind the dev server to 0.0.0.0 and declare PORT in package.json.", false},
		{"org slug any case", "Clone ACME-CORP first.", true},
		{"repo name", "In shop-web the RUN script uses pnpm.", true},
		{"full name", "acme-corp/shop-web needs node 22", true},
		{"org display name", "acme corp uses yarn", true},
		{"part inside a longer word", "shopping-website setup", false},
		{"name equal to a tag", "next dev --hostname 0.0.0.0", false},
		{"short owner ignored", "xy is short", false},
		{"https url", "See https://example.test/docs", true},
		{"scheme-only url", "redis://cache:6379 works", true},
		{"www", "check www.example for it", true},
		{"domain", "deploys to app.example.com", true},
		{"vercel domain", "use the preview at foo.vercel.app", true},
		{"email", "ask dev@example.org", true},
		{"mac home", "edit /Users/jane/project/.env", true},
		{"config file is not a domain", "edit vite.config.ts and next.config.js", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			why := SourceLeak(c.text, names, tags)
			if (why != "") != c.leak {
				t.Fatalf("SourceLeak(%q) = %q, want leak=%v", c.text, why, c.leak)
			}
		})
	}
}

func TestNormalizeTagSet(t *testing.T) {
	got := NormalizeTagSet([]string{"b", " a", "", "b"})
	if strings.Join(got, ",") != "a,b" {
		t.Fatalf("got %v", got)
	}
}
