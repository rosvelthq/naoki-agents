package library

import (
	"errors"
	"testing"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

func TestParseMentions(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"single", "hey @frontend-agent please check", []string{"frontend-agent"}},
		{"start of message", "@backend-agent status?", []string{"backend-agent"}},
		{"dedupes and keeps order", "@a-bot then @b-bot then @a-bot", []string{"a-bot", "b-bot"}},
		{"normalizes case and separators", "ping @Frontend_Agent", []string{"frontend-agent"}},
		{"ignores emails", "mail me at teammate@example.com", nil},
		{"no mention", "just words", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseMentions(tc.content)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseMentions(%q) = %v, want %v", tc.content, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("ParseMentions(%q) = %v, want %v", tc.content, got, tc.want)
				}
			}
		})
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Frontend Agent":   "frontend-agent",
		"frontend-agent":   "frontend-agent",
		"  QA / Reviewer ": "qa-reviewer",
		"náoki":            "n-oki",
		"":                 "",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveMentionedAgent(t *testing.T) {
	agents := []organization.Agent{
		{ID: "a1", Name: "Frontend Agent", Status: organization.AgentStatusActive},
		{ID: "a2", Name: "Backend Agent", Status: organization.AgentStatusActive},
		{ID: "a3", Name: "Disabled Agent", Status: organization.AgentStatusDisabled},
	}

	t.Run("resolves first mentioned active agent", func(t *testing.T) {
		got, err := ResolveMentionedAgent("cc @backend-agent and @frontend-agent", agents)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != "a2" {
			t.Fatalf("resolved %s, want a2", got.ID)
		}
	})

	t.Run("skips unknown mention and resolves next", func(t *testing.T) {
		got, err := ResolveMentionedAgent("hey @nobody and @frontend-agent", agents)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != "a1" {
			t.Fatalf("resolved %s, want a1", got.ID)
		}
	})

	t.Run("no mention", func(t *testing.T) {
		if _, err := ResolveMentionedAgent("plain message", agents); !errors.Is(err, ticket.ErrNoAgentMention) {
			t.Fatalf("err = %v, want ErrNoAgentMention", err)
		}
	})

	t.Run("mention of disabled agent is not found", func(t *testing.T) {
		if _, err := ResolveMentionedAgent("@disabled-agent do it", agents); !errors.Is(err, ticket.ErrMentionedAgentNotFound) {
			t.Fatalf("err = %v, want ErrMentionedAgentNotFound", err)
		}
	})

	t.Run("ambiguous slug", func(t *testing.T) {
		dup := append(agents, organization.Agent{ID: "a4", Name: "frontend agent", Status: organization.AgentStatusActive})
		if _, err := ResolveMentionedAgent("@frontend-agent go", dup); !errors.Is(err, ticket.ErrMentionedAgentAmbiguous) {
			t.Fatalf("err = %v, want ErrMentionedAgentAmbiguous", err)
		}
	})
}
