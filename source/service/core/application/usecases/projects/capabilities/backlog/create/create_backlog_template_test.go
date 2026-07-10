package create

import (
	"testing"

	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/domain/template"
)

func TestBestTemplateMatch_PicksByStackAnswer(t *testing.T) {
	rows := []template.Template{
		{ID: "tmpl-next", PackageID: "nextjs-starter", Name: "Next.js Starter",
			Stacks: template.Stacks{"project": {"next": "15", "react": "19"}}},
		{ID: "tmpl-rn", PackageID: "expo-react-native", Name: "Expo React Native",
			Stacks: template.Stacks{"project": {"react-native": "0.74", "expo": "51"}}},
		{ID: "tmpl-go", PackageID: "go-api", Name: "Go API",
			Stacks: template.Stacks{"project": {"go": "1.22"}}},
	}

	cmd := Command{
		Backlog: backlog.Backlog{ProductType: backlog.ProductTypeMobile},
		Clarifications: []Clarification{
			{Question: "Which tech stack?", Answer: "React Native with Expo"},
			{Question: "Design style?", Answer: "Minimal"},
		},
	}

	best := bestTemplateMatch(rows, cmd)
	if best == nil {
		t.Fatal("expected a match")
	}
	if best.ID != "tmpl-rn" {
		t.Errorf("best = %q, want tmpl-rn (Expo React Native)", best.ID)
	}
}

func TestBestTemplateMatch_NoSignalReturnsNil(t *testing.T) {
	rows := []template.Template{
		{ID: "tmpl-next", Name: "Next.js Starter", Stacks: template.Stacks{"project": {"next": "15"}}},
	}
	if best := bestTemplateMatch(rows, Command{}); best != nil {
		t.Errorf("expected nil match, got %q", best.ID)
	}
}

func TestTemplateKeywords_DropsStopwordsAndShortTokens(t *testing.T) {
	cmd := Command{
		Backlog: backlog.Backlog{
			ProductType: backlog.ProductTypeWeb,
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{{Tech: "Next.js · Supabase"}}},
			},
		},
		Clarifications: []Clarification{
			{Question: "What design style do you want?", Answer: "Use a minimal style"},
		},
	}
	got := templateKeywords(cmd)

	want := map[string]bool{"next": true, "js": true, "supabase": true, "minimal": true, "web": true}
	for w := range want {
		if !contains(got, w) {
			t.Errorf("expected keyword %q in %v", w, got)
		}
	}
	for _, bad := range []string{"style", "use", "a", "what", "do", "you"} {
		if contains(got, bad) {
			t.Errorf("did not expect stopword/short token %q in %v", bad, got)
		}
	}
}

func TestCommandForRepositoryTemplate_UsesRepositorySignals(t *testing.T) {
	rows := []template.Template{
		{ID: "tmpl-next", PackageID: "nextjs-starter", Name: "Next.js Starter",
			Stacks: template.Stacks{"project": {"next": "15", "react": "19"}}},
		{ID: "tmpl-express", PackageID: "express-api", Name: "Express API",
			Stacks: template.Stacks{"project": {"express": "5", "node": "22"}}},
	}
	cmd := Command{Backlog: backlog.Backlog{ProductType: backlog.ProductTypeFullstack}}

	frontend := commandForRepositoryTemplate(cmd, PlannedRepository{
		Name:         "Support Web",
		Role:         "customer and agent interface",
		ProductType:  "web",
		TemplateHint: "next react frontend",
	})
	backend := commandForRepositoryTemplate(cmd, PlannedRepository{
		Name:         "Support API",
		Role:         "server logic",
		ProductType:  "api",
		TemplateHint: "express node api",
	})

	if best := bestTemplateMatch(rows, frontend); best == nil || best.ID != "tmpl-next" {
		t.Fatalf("frontend best = %+v, want tmpl-next", best)
	}
	if best := bestTemplateMatch(rows, backend); best == nil || best.ID != "tmpl-express" {
		t.Fatalf("backend best = %+v, want tmpl-express", best)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
