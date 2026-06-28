package create

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/backlog"
)

func TestBuildTechSkillContent_ListsDetectedStackWithDeepDocs(t *testing.T) {
	cmd := Command{
		Name: "Trail",
		Backlog: backlog.Backlog{
			ProductType: backlog.ProductTypeMobile,
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{{Tech: "Expo · Supabase"}}},
			},
		},
	}

	got := buildTechSkillContent(cmd)

	for _, want := range []string{
		"## Technologies to master",
		"- **Expo**",
		"https://docs.expo.dev/router/advanced/native-tabs/",       // deep: native tabs
		"https://docs.expo.dev/versions/latest/sdk/router/ui/",     // deep: router UI
		"https://docs.expo.dev/develop/user-interface/safe-areas/", // deep: safe areas
		"- **Supabase**",
		"https://supabase.com/docs/guides/auth", // deep: auth
		"https://supabase.com/docs/guides/database/postgres/row-level-security", // deep: RLS
		"Become an expert", // mastery directive
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected content to contain %q\n--- got ---\n%s", want, got)
		}
	}
}

func TestBuildTechSkillContent_UnknownTechStillGetsResearchDirective(t *testing.T) {
	cmd := Command{
		Name: "Niche",
		Backlog: backlog.Backlog{
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{{Tech: "Gleam · Roc"}}},
			},
		},
	}

	got := buildTechSkillContent(cmd)

	for _, want := range []string{
		"**Gleam** — find and study the official docs",
		"**Roc** — find and study the official docs",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected research directive for unknown tech: %q\n--- got ---\n%s", want, got)
		}
	}
}

func TestBuildTechSkillContent_PicksTechFromClarifications(t *testing.T) {
	cmd := Command{
		Name:    "Mobile",
		Backlog: backlog.Backlog{ProductType: backlog.ProductTypeMobile},
		Clarifications: []Clarification{
			{Question: "Which stack?", Answer: "Build it with Expo and Supabase"},
		},
	}

	got := buildTechSkillContent(cmd)
	if !strings.Contains(got, "- **Expo**") {
		t.Errorf("expected Expo picked from clarifications\n--- got ---\n%s", got)
	}
	if !strings.Contains(got, "https://docs.expo.dev/router/advanced/native-tabs/") {
		t.Errorf("expected deep Expo docs link\n--- got ---\n%s", got)
	}
	if !strings.Contains(got, "- **Supabase**") {
		t.Errorf("expected Supabase picked from clarifications\n--- got ---\n%s", got)
	}
}

func TestBuildTechSkillContent_AddsMigrationSectionWhenMigrating(t *testing.T) {
	cmd := Command{
		Name: "Legacy",
		Backlog: backlog.Backlog{
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{{Tech: "Expo"}}},
			},
		},
		Clarifications: []Clarification{
			{Question: "Any version constraints?", Answer: "We need to migrate from Expo SDK 49 to 51"},
		},
	}

	got := buildTechSkillContent(cmd)
	if !strings.Contains(got, "## Versions & migration") {
		t.Fatalf("expected migration section\n--- got ---\n%s", got)
	}
	if !strings.Contains(got, "BOTH the current and the target version") {
		t.Errorf("expected guidance to learn both versions\n--- got ---\n%s", got)
	}
}

func TestBuildTechSkillContent_AlwaysIncludesDockerHostnameGotcha(t *testing.T) {
	cmd := Command{
		Name: "Shop",
		Backlog: backlog.Backlog{
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{{Tech: "Go"}}},
			},
		},
	}

	got := buildTechSkillContent(cmd)
	if !strings.Contains(got, "[a-z0-9-]") {
		t.Errorf("expected Docker hostname rule\n--- got ---\n%s", got)
	}
	for _, want := range []string{"accents or tildes", "cannot start or end with a hyphen"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected Docker gotcha to contain %q", want)
		}
	}
}

func TestBuildTechSkillContent_CoversBackendStacks(t *testing.T) {
	cmd := Command{
		Name: "Enterprise",
		Backlog: backlog.Backlog{
			Sections: []backlog.BacklogSection{
				{Children: []backlog.BacklogTask{
					{Tech: "Go · Rust · Java"},
					{Tech: "Spring Boot · Express · Laravel · COBOL"},
				}},
			},
		},
	}

	got := buildTechSkillContent(cmd)

	wants := map[string]string{
		"Go":          "https://go.dev/doc/",
		"Rust":        "https://doc.rust-lang.org/book/",
		"Java":        "https://docs.oracle.com/en/java/javase/",
		"Spring Boot": "https://docs.spring.io/spring-boot/index.html",
		"Express":     "https://expressjs.com/en/guide/routing.html",
		"Laravel":     "https://laravel.com/docs/eloquent",
		"COBOL":       "https://www.ibm.com/docs/en/cobol-zos",
	}
	for tech, url := range wants {
		if !strings.Contains(got, "- **"+tech+"**") {
			t.Errorf("expected section for %q\n--- got ---\n%s", tech, got)
		}
		if !strings.Contains(got, url) {
			t.Errorf("expected %q deep link %q", tech, url)
		}
	}
}

func TestBuildTechSkillContent_NoTechReturnsEmpty(t *testing.T) {
	cmd := Command{
		Name: "Mystery",
		Clarifications: []Clarification{
			{Question: "Vibe?", Answer: "Cozy and minimal"},
		},
	}

	if got := buildTechSkillContent(cmd); got != "" {
		t.Errorf("expected empty content for unknown stack, got:\n%s", got)
	}
}
