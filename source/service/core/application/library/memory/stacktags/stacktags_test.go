package stacktags_test

import (
	"reflect"
	"testing"

	"naokiagents/service/core/application/library/memory/stacktags"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"next with pnpm", []string{"package.json", "pnpm-lock.yaml", "next.config.mjs", "README.md"},
			[]string{"next", "node", "pnpm"}},
		{"vite", []string{"package.json", "vite.config.ts"}, []string{"node", "vite"}},
		{"rails", []string{"Gemfile", "config/application.rb", "bin/rails"}, []string{"rails", "ruby"}},
		{"laravel", []string{"composer.json", "artisan"}, []string{"composer", "laravel", "php"}},
		{"maven", []string{"pom.xml"}, []string{"java", "jvm", "maven"}},
		{"gradle kotlin", []string{"build.gradle.kts", "gradlew", "src/Main.kt"}, []string{"gradle", "jvm", "kotlin"}},
		{"go", []string{"go.mod", "main.go"}, []string{"go"}},
		{"rust", []string{"Cargo.toml"}, []string{"cargo", "rust"}},
		{"elixir", []string{"mix.exs"}, []string{"elixir", "mix"}},
		{"django", []string{"manage.py", "requirements.txt"}, []string{"django", "pip", "python"}},
		{"pyproject", []string{"pyproject.toml"}, []string{"python"}},
		{"compose and docker", []string{"docker-compose.yml", "Dockerfile"}, []string{"compose", "docker", "docker-compose"}},
		{"compose yaml extension", []string{"compose.yaml"}, []string{"compose", "docker", "docker-compose"}},
		{"static", []string{"index.html", "style.css"}, []string{"html", "static"}},
		{"index.html next to a manifest is not static", []string{"index.html", "package.json"}, []string{"node"}},
		{"index.html next to a Dockerfile is still static", []string{"index.html", "Dockerfile"}, []string{"docker", "html", "static"}},
		{"monorepo packages", []string{"package.json", "apps/web/next.config.js", "packages/ui/vite.config.ts", "apps/api/go.mod"},
			[]string{"go", "next", "node", "vite"}},
		{"too deep is ignored", []string{"apps/web/src/lib/go.mod", "a/b/c/Cargo.toml", "vendor/pkg/go.mod"}, []string{}},
		{"unknown top-level dir one level is not a project", []string{"docs/Cargo.toml"}, []string{}},
		{"empty", nil, []string{}},
		{"dot slash prefix", []string{"./go.mod", "/Cargo.toml"}, []string{"cargo", "go", "rust"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stacktags.Detect(c.paths)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Detect(%v) = %v, want %v", c.paths, got, c.want)
			}
		})
	}
}

func TestDetectCapsTheTags(t *testing.T) {
	got := stacktags.Detect([]string{
		"package.json", "pnpm-workspace.yaml", "next.config.js", "vite.config.js", "Gemfile", "bin/rails",
		"composer.json", "pom.xml", "build.gradle.kts", "go.mod", "Cargo.toml", "mix.exs", "manage.py", "Dockerfile",
	})
	if len(got) != stacktags.Max {
		t.Fatalf("len = %d, want %d: %v", len(got), stacktags.Max, got)
	}
}
