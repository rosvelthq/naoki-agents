package create

import (
	"fmt"
	"regexp"
	"strings"
)

// docLink is a single deep reference into a technology's official documentation.
type docLink struct {
	label string
	url   string
}

// techDocs curates the documentation for a well-known technology: the keys it is
// matched by and the deep links into the sections that actually matter. These are
// starting points — the skill still tells the agent to study the live docs and
// research anything not listed here.
type techDocs struct {
	name  string // canonical display name
	keys  []string
	links []docLink
}

var techDocsRegistry = []techDocs{
	// ---- Frontend web ----
	{name: "React", keys: []string{"react"}, links: []docLink{
		{"Learn React", "https://react.dev/learn"},
		{"Hooks reference", "https://react.dev/reference/react/hooks"},
		{"Thinking in React", "https://react.dev/learn/thinking-in-react"},
	}},
	{name: "Vue", keys: []string{"vue", "vue.js", "vuejs"}, links: []docLink{
		{"Guide", "https://vuejs.org/guide/introduction.html"},
		{"API reference", "https://vuejs.org/api/"},
	}},
	{name: "Angular", keys: []string{"angular"}, links: []docLink{
		{"Docs", "https://angular.dev/"},
		{"Tutorials", "https://angular.dev/tutorials"},
	}},
	{name: "Svelte", keys: []string{"svelte"}, links: []docLink{
		{"Svelte docs", "https://svelte.dev/docs/svelte/overview"},
		{"SvelteKit", "https://svelte.dev/docs/kit/introduction"},
	}},

	// ---- Full-stack web (TS) ----
	{name: "Next.js", keys: []string{"next.js", "nextjs"}, links: []docLink{
		{"App Router docs", "https://nextjs.org/docs/app"},
		{"Routing fundamentals", "https://nextjs.org/docs/app/building-your-application/routing"},
		{"Data fetching", "https://nextjs.org/docs/app/building-your-application/data-fetching"},
		{"Caching", "https://nextjs.org/docs/app/building-your-application/caching"},
		{"Server Actions & mutations", "https://nextjs.org/docs/app/building-your-application/data-fetching/server-actions-and-mutations"},
		{"Deploying", "https://nextjs.org/docs/app/building-your-application/deploying"},
	}},
	{name: "Nuxt", keys: []string{"nuxt", "nuxt.js"}, links: []docLink{
		{"Docs", "https://nuxt.com/docs"},
	}},
	{name: "Remix", keys: []string{"remix"}, links: []docLink{
		{"Docs", "https://remix.run/docs/en/main"},
	}},
	{name: "Astro", keys: []string{"astro"}, links: []docLink{
		{"Docs", "https://docs.astro.build/"},
	}},
	{name: "tRPC", keys: []string{"trpc"}, links: []docLink{
		{"Docs", "https://trpc.io/docs"},
	}},
	{name: "Tailwind CSS", keys: []string{"tailwind", "tailwindcss"}, links: []docLink{
		{"Installation", "https://tailwindcss.com/docs/installation"},
		{"Configuration", "https://tailwindcss.com/docs/configuration"},
		{"Content configuration (avoid purged classes)", "https://tailwindcss.com/docs/content-configuration"},
		{"Theme", "https://tailwindcss.com/docs/theme"},
	}},

	// ---- JavaScript / TypeScript backend ----
	{name: "TypeScript", keys: []string{"typescript"}, links: []docLink{
		{"Handbook", "https://www.typescriptlang.org/docs/handbook/intro.html"},
		{"tsconfig reference", "https://www.typescriptlang.org/tsconfig/"},
	}},
	{name: "Node.js", keys: []string{"node.js", "nodejs", "node"}, links: []docLink{
		{"API reference", "https://nodejs.org/docs/latest/api/"},
		{"Learn / guides", "https://nodejs.org/en/learn"},
	}},
	{name: "Express", keys: []string{"express", "express.js", "expressjs"}, links: []docLink{
		{"Routing guide", "https://expressjs.com/en/guide/routing.html"},
		{"Using middleware", "https://expressjs.com/en/guide/using-middleware.html"},
		{"API 4.x", "https://expressjs.com/en/4x/api.html"},
	}},
	{name: "NestJS", keys: []string{"nestjs", "nest.js"}, links: []docLink{
		{"Documentation", "https://docs.nestjs.com/"},
	}},
	{name: "Fastify", keys: []string{"fastify"}, links: []docLink{
		{"Documentation", "https://fastify.dev/docs/latest/"},
	}},

	// ---- Python backend / data / ML ----
	{name: "Python", keys: []string{"python"}, links: []docLink{
		{"Docs", "https://docs.python.org/3/"},
		{"Tutorial", "https://docs.python.org/3/tutorial/"},
	}},
	{name: "FastAPI", keys: []string{"fastapi"}, links: []docLink{
		{"Docs", "https://fastapi.tiangolo.com/"},
		{"Tutorial - user guide", "https://fastapi.tiangolo.com/tutorial/"},
	}},
	{name: "Django", keys: []string{"django"}, links: []docLink{
		{"Docs", "https://docs.djangoproject.com/en/stable/"},
		{"Models & ORM", "https://docs.djangoproject.com/en/stable/topics/db/models/"},
	}},
	{name: "Flask", keys: []string{"flask"}, links: []docLink{
		{"Docs", "https://flask.palletsprojects.com/en/stable/"},
	}},

	// ---- Java / Kotlin / JVM ----
	{name: "Java", keys: []string{"java"}, links: []docLink{
		{"Java SE docs", "https://docs.oracle.com/en/java/javase/"},
		{"Learn Java", "https://dev.java/learn/"},
	}},
	{name: "Spring Boot", keys: []string{"spring boot", "springboot", "spring"}, links: []docLink{
		{"Reference docs", "https://docs.spring.io/spring-boot/index.html"},
		{"Guides", "https://spring.io/guides"},
		{"Spring Data JPA", "https://docs.spring.io/spring-data/jpa/reference/"},
		{"Spring Security", "https://docs.spring.io/spring-security/reference/"},
	}},
	{name: "Quarkus", keys: []string{"quarkus"}, links: []docLink{
		{"Guides", "https://quarkus.io/guides/"},
	}},
	{name: "Micronaut", keys: []string{"micronaut"}, links: []docLink{
		{"User guide", "https://docs.micronaut.io/latest/guide/"},
	}},
	{name: "Kotlin", keys: []string{"kotlin"}, links: []docLink{
		{"Docs", "https://kotlinlang.org/docs/home.html"},
	}},
	{name: "Ktor", keys: []string{"ktor"}, links: []docLink{
		{"Docs", "https://ktor.io/docs/"},
	}},
	{name: "Kotlin Multiplatform", keys: []string{"kotlin multiplatform", "kmp"}, links: []docLink{
		{"Get started", "https://www.jetbrains.com/help/kotlin-multiplatform-dev/get-started.html"},
	}},
	{name: "Scala", keys: []string{"scala"}, links: []docLink{
		{"Docs", "https://docs.scala-lang.org/"},
	}},
	{name: "Play Framework", keys: []string{"play framework", "play"}, links: []docLink{
		{"Docs", "https://www.playframework.com/documentation/latest/Home"},
	}},
	{name: "Apache Pekko / Akka", keys: []string{"pekko", "akka"}, links: []docLink{
		{"Pekko HTTP", "https://pekko.apache.org/docs/pekko-http/current/"},
	}},

	// ---- .NET ----
	{name: "C#", keys: []string{"c#", "csharp"}, links: []docLink{
		{"C# docs", "https://learn.microsoft.com/en-us/dotnet/csharp/"},
	}},
	{name: "ASP.NET Core", keys: []string{".net", "dotnet", "asp.net", "asp.net core", "aspnet"}, links: []docLink{
		{"ASP.NET Core", "https://learn.microsoft.com/en-us/aspnet/core/"},
		{".NET docs", "https://learn.microsoft.com/en-us/dotnet/"},
	}},
	{name: ".NET MAUI", keys: []string{"maui", ".net maui", "winui", "wpf"}, links: []docLink{
		{"MAUI docs", "https://learn.microsoft.com/en-us/dotnet/maui/"},
	}},

	// ---- Go ----
	{name: "Go", keys: []string{"go", "golang"}, links: []docLink{
		{"Documentation", "https://go.dev/doc/"},
		{"Effective Go", "https://go.dev/doc/effective_go"},
		{"Standard library", "https://pkg.go.dev/std"},
	}},
	{name: "Gin", keys: []string{"gin"}, links: []docLink{
		{"Docs", "https://gin-gonic.com/docs/"},
	}},
	{name: "Echo", keys: []string{"echo"}, links: []docLink{
		{"Guide", "https://echo.labstack.com/docs"},
	}},
	{name: "Fiber", keys: []string{"fiber"}, links: []docLink{
		{"Docs", "https://docs.gofiber.io/"},
	}},
	{name: "Chi", keys: []string{"chi"}, links: []docLink{
		{"Docs", "https://go-chi.io/"},
	}},

	// ---- Rust ----
	{name: "Rust", keys: []string{"rust"}, links: []docLink{
		{"The Book", "https://doc.rust-lang.org/book/"},
		{"Standard library", "https://doc.rust-lang.org/std/"},
		{"Rust by Example", "https://doc.rust-lang.org/rust-by-example/"},
	}},
	{name: "Axum", keys: []string{"axum"}, links: []docLink{
		{"Docs", "https://docs.rs/axum/latest/axum/"},
	}},
	{name: "Actix Web", keys: []string{"actix", "actix web", "actix-web"}, links: []docLink{
		{"Docs", "https://actix.rs/docs/"},
	}},
	{name: "Rocket", keys: []string{"rocket"}, links: []docLink{
		{"Guide", "https://rocket.rs/guide/v0.5/"},
	}},
	{name: "Tokio", keys: []string{"tokio"}, links: []docLink{
		{"Tutorial", "https://tokio.rs/tokio/tutorial"},
	}},

	// ---- PHP / Ruby ----
	{name: "PHP", keys: []string{"php"}, links: []docLink{
		{"Manual", "https://www.php.net/manual/en/"},
	}},
	{name: "Laravel", keys: []string{"laravel"}, links: []docLink{
		{"Documentation", "https://laravel.com/docs"},
		{"Eloquent ORM", "https://laravel.com/docs/eloquent"},
		{"Routing", "https://laravel.com/docs/routing"},
	}},
	{name: "Symfony", keys: []string{"symfony"}, links: []docLink{
		{"Docs", "https://symfony.com/doc/current/index.html"},
	}},
	{name: "Ruby", keys: []string{"ruby"}, links: []docLink{
		{"Documentation", "https://www.ruby-lang.org/en/documentation/"},
	}},
	{name: "Ruby on Rails", keys: []string{"rails", "ruby on rails"}, links: []docLink{
		{"Guides", "https://guides.rubyonrails.org/"},
		{"API", "https://api.rubyonrails.org/"},
	}},

	// ---- Functional / concurrent ----
	{name: "Elixir", keys: []string{"elixir"}, links: []docLink{
		{"Docs", "https://elixir-lang.org/docs.html"},
	}},
	{name: "Phoenix", keys: []string{"phoenix"}, links: []docLink{
		{"Docs", "https://hexdocs.pm/phoenix/overview.html"},
	}},

	// ---- Legacy / mainframe ----
	{name: "COBOL", keys: []string{"cobol"}, links: []docLink{
		{"IBM Enterprise COBOL for z/OS", "https://www.ibm.com/docs/en/cobol-zos"},
		{"GnuCOBOL", "https://gnucobol.sourceforge.io/"},
	}},
	{name: "CICS", keys: []string{"cics"}, links: []docLink{
		{"IBM CICS Transaction Server", "https://www.ibm.com/docs/en/cics-ts"},
	}},
	{name: "JCL", keys: []string{"jcl"}, links: []docLink{
		{"z/OS MVS JCL reference", "https://www.ibm.com/docs/en/zos"},
	}},
	{name: "Db2", keys: []string{"db2"}, links: []docLink{
		{"IBM Db2", "https://www.ibm.com/docs/en/db2"},
	}},

	// ---- Mobile ----
	{name: "Swift", keys: []string{"swift"}, links: []docLink{
		{"Swift docs", "https://www.swift.org/documentation/"},
		{"SwiftUI", "https://developer.apple.com/documentation/swiftui/"},
		{"UIKit", "https://developer.apple.com/documentation/uikit"},
	}},
	{name: "Android", keys: []string{"android", "android sdk", "jetpack", "jetpack compose"}, links: []docLink{
		{"Android developers", "https://developer.android.com/develop"},
		{"Jetpack Compose", "https://developer.android.com/develop/ui/compose/documentation"},
	}},
	{name: "Flutter", keys: []string{"flutter"}, links: []docLink{
		{"Docs", "https://docs.flutter.dev/"},
		{"Cookbook", "https://docs.flutter.dev/cookbook"},
	}},
	{name: "Dart", keys: []string{"dart"}, links: []docLink{
		{"Guides", "https://dart.dev/guides"},
	}},
	{name: "Expo", keys: []string{"expo"}, links: []docLink{
		{"Getting started", "https://docs.expo.dev/"},
		{"Expo Router (file-based routing)", "https://docs.expo.dev/router/introduction/"},
		{"Native tabs", "https://docs.expo.dev/router/advanced/native-tabs/"},
		{"Router UI primitives (navigators)", "https://docs.expo.dev/versions/latest/sdk/router/ui/"},
		{"Safe areas (notches, status bar)", "https://docs.expo.dev/develop/user-interface/safe-areas/"},
		{"Expo SDK index", "https://docs.expo.dev/versions/latest/"},
		{"EAS Build", "https://docs.expo.dev/build/introduction/"},
	}},
	{name: "React Native", keys: []string{"react native", "react-native"}, links: []docLink{
		{"Getting started", "https://reactnative.dev/docs/getting-started"},
		{"Core components & APIs", "https://reactnative.dev/docs/components-and-apis"},
		{"ScrollView", "https://reactnative.dev/docs/scrollview"},
		{"FlatList (virtualized lists)", "https://reactnative.dev/docs/flatlist"},
	}},

	// ---- Desktop ----
	{name: "Electron", keys: []string{"electron"}, links: []docLink{
		{"Docs", "https://www.electronjs.org/docs/latest"},
	}},
	{name: "Tauri", keys: []string{"tauri"}, links: []docLink{
		{"Docs", "https://tauri.app/start/"},
	}},
	{name: "Qt", keys: []string{"qt"}, links: []docLink{
		{"Docs", "https://doc.qt.io/"},
	}},
	{name: "wxWidgets", keys: []string{"wxwidgets"}, links: []docLink{
		{"Docs", "https://docs.wxwidgets.org/"},
	}},

	// ---- Systems / low-level ----
	{name: "C", keys: []string{"c"}, links: []docLink{
		{"C reference", "https://en.cppreference.com/w/c"},
	}},
	{name: "C++", keys: []string{"c++", "cpp"}, links: []docLink{
		{"cppreference", "https://en.cppreference.com/w/"},
		{"Boost libraries", "https://www.boost.org/doc/"},
	}},

	// ---- DevOps / Cloud / infra ----
	{name: "Docker", keys: []string{"docker"}, links: []docLink{
		{"Get started", "https://docs.docker.com/get-started/"},
		{"Dockerfile reference", "https://docs.docker.com/reference/dockerfile/"},
		{"Compose file reference", "https://docs.docker.com/compose/compose-file/"},
		{"Compose networking (service DNS)", "https://docs.docker.com/compose/how-tos/networking/"},
	}},
	{name: "Kubernetes", keys: []string{"kubernetes", "k8s"}, links: []docLink{
		{"Docs", "https://kubernetes.io/docs/home/"},
		{"Concepts", "https://kubernetes.io/docs/concepts/"},
	}},
	{name: "Terraform", keys: []string{"terraform"}, links: []docLink{
		{"Docs", "https://developer.hashicorp.com/terraform/docs"},
	}},
	{name: "Ansible", keys: []string{"ansible"}, links: []docLink{
		{"Docs", "https://docs.ansible.com/ansible/latest/"},
	}},
	{name: "Bash", keys: []string{"bash"}, links: []docLink{
		{"Reference manual", "https://www.gnu.org/software/bash/manual/bash.html"},
	}},

	// ---- Data engineering ----
	{name: "Apache Spark", keys: []string{"spark", "apache spark"}, links: []docLink{
		{"Docs", "https://spark.apache.org/docs/latest/"},
	}},
	{name: "Apache Airflow", keys: []string{"airflow"}, links: []docLink{
		{"Docs", "https://airflow.apache.org/docs/"},
	}},
	{name: "dbt", keys: []string{"dbt"}, links: []docLink{
		{"Docs", "https://docs.getdbt.com/"},
	}},
	{name: "Apache Kafka", keys: []string{"kafka"}, links: []docLink{
		{"Docs", "https://kafka.apache.org/documentation/"},
	}},

	// ---- Data science / ML / AI apps ----
	{name: "pandas", keys: []string{"pandas"}, links: []docLink{
		{"Docs", "https://pandas.pydata.org/docs/"},
	}},
	{name: "NumPy", keys: []string{"numpy"}, links: []docLink{
		{"Docs", "https://numpy.org/doc/stable/"},
	}},
	{name: "PyTorch", keys: []string{"pytorch"}, links: []docLink{
		{"Docs", "https://pytorch.org/docs/stable/index.html"},
	}},
	{name: "TensorFlow", keys: []string{"tensorflow"}, links: []docLink{
		{"API docs", "https://www.tensorflow.org/api_docs"},
	}},
	{name: "scikit-learn", keys: []string{"scikit-learn", "sklearn", "scikit learn"}, links: []docLink{
		{"Docs", "https://scikit-learn.org/stable/"},
	}},
	{name: "LangChain", keys: []string{"langchain"}, links: []docLink{
		{"Docs", "https://python.langchain.com/docs/introduction/"},
	}},
	{name: "LlamaIndex", keys: []string{"llamaindex", "llama index"}, links: []docLink{
		{"Docs", "https://docs.llamaindex.ai/en/stable/"},
	}},
	{name: "Ray", keys: []string{"ray"}, links: []docLink{
		{"Docs", "https://docs.ray.io/en/latest/"},
	}},

	// ---- Realtime / messaging ----
	{name: "WebSockets", keys: []string{"websocket", "websockets"}, links: []docLink{
		{"MDN WebSocket API", "https://developer.mozilla.org/en-US/docs/Web/API/WebSockets_API"},
	}},
	{name: "Socket.IO", keys: []string{"socket.io", "socketio"}, links: []docLink{
		{"Docs", "https://socket.io/docs/v4/"},
	}},
	{name: "NATS", keys: []string{"nats"}, links: []docLink{
		{"Docs", "https://docs.nats.io/"},
	}},
	{name: "gRPC", keys: []string{"grpc"}, links: []docLink{
		{"Docs", "https://grpc.io/docs/"},
	}},
	{name: "RabbitMQ", keys: []string{"rabbitmq"}, links: []docLink{
		{"Docs", "https://www.rabbitmq.com/docs"},
	}},

	// ---- Blockchain / Web3 ----
	{name: "Solidity", keys: []string{"solidity"}, links: []docLink{
		{"Docs", "https://docs.soliditylang.org/"},
	}},
	{name: "Foundry", keys: []string{"foundry"}, links: []docLink{
		{"Foundry Book", "https://book.getfoundry.sh/"},
	}},
	{name: "Hardhat", keys: []string{"hardhat"}, links: []docLink{
		{"Docs", "https://hardhat.org/docs"},
	}},
	{name: "Solana", keys: []string{"solana"}, links: []docLink{
		{"Docs", "https://solana.com/docs"},
	}},

	// ---- Embedded / IoT ----
	{name: "Arduino", keys: []string{"arduino"}, links: []docLink{
		{"Docs", "https://docs.arduino.cc/"},
	}},
	{name: "Zephyr", keys: []string{"zephyr"}, links: []docLink{
		{"Docs", "https://docs.zephyrproject.org/latest/"},
	}},
	{name: "FreeRTOS", keys: []string{"freertos"}, links: []docLink{
		{"Docs", "https://www.freertos.org/Documentation/RTOS_book.html"},
	}},
	{name: "ESP-IDF", keys: []string{"esp-idf", "espidf", "esp32"}, links: []docLink{
		{"Docs", "https://docs.espressif.com/projects/esp-idf/en/latest/"},
	}},
	{name: "MicroPython", keys: []string{"micropython"}, links: []docLink{
		{"Docs", "https://docs.micropython.org/en/latest/"},
	}},

	// ---- Databases / backend infra ----
	{name: "PostgreSQL", keys: []string{"postgres", "postgresql"}, links: []docLink{
		{"Documentation", "https://www.postgresql.org/docs/current/"},
		{"Indexes", "https://www.postgresql.org/docs/current/indexes.html"},
		{"Transactions", "https://www.postgresql.org/docs/current/tutorial-transactions.html"},
	}},
	{name: "MySQL", keys: []string{"mysql"}, links: []docLink{
		{"Docs", "https://dev.mysql.com/doc/"},
	}},
	{name: "Redis", keys: []string{"redis"}, links: []docLink{
		{"Docs", "https://redis.io/docs/latest/"},
	}},
	{name: "Cassandra", keys: []string{"cassandra"}, links: []docLink{
		{"Docs", "https://cassandra.apache.org/doc/latest/"},
	}},
	{name: "MongoDB", keys: []string{"mongodb", "mongo"}, links: []docLink{
		{"Docs", "https://www.mongodb.com/docs/"},
	}},
	{name: "Oracle PL/SQL", keys: []string{"pl/sql", "plsql", "oracle"}, links: []docLink{
		{"Database docs", "https://docs.oracle.com/en/database/"},
	}},
	{name: "Prisma", keys: []string{"prisma"}, links: []docLink{
		{"ORM docs", "https://www.prisma.io/docs/orm"},
		{"Prisma schema", "https://www.prisma.io/docs/orm/prisma-schema"},
		{"Migrations", "https://www.prisma.io/docs/orm/prisma-migrate"},
	}},
	{name: "Supabase", keys: []string{"supabase"}, links: []docLink{
		{"Auth", "https://supabase.com/docs/guides/auth"},
		{"Database", "https://supabase.com/docs/guides/database/overview"},
		{"Row Level Security", "https://supabase.com/docs/guides/database/postgres/row-level-security"},
		{"Storage", "https://supabase.com/docs/guides/storage"},
		{"Realtime", "https://supabase.com/docs/guides/realtime"},
		{"Edge Functions", "https://supabase.com/docs/guides/functions"},
		{"JavaScript client", "https://supabase.com/docs/reference/javascript/introduction"},
	}},

	// ---- Payments ----
	{name: "Stripe", keys: []string{"stripe"}, links: []docLink{
		{"Payments", "https://docs.stripe.com/payments"},
		{"Checkout", "https://docs.stripe.com/payments/checkout"},
		{"Webhooks", "https://docs.stripe.com/webhooks"},
	}},
}

// ambiguousProseKeys are technology keys that are also common English words, so
// they are only matched from the structured per-task tech (exact match) and never
// harvested from free-text clarifications, to avoid false positives.
var ambiguousProseKeys = map[string]bool{
	"go": true, "echo": true, "play": true, "ray": true, "spark": true,
	"chi": true, "gin": true, "c": true, "qt": true, "dart": true,
}

// docsForTech returns the curated deep docs for a technology, matching by any of
// its keys. The bool is false when the technology is not in the registry.
func docsForTech(tech string) (techDocs, bool) {
	key := strings.ToLower(strings.TrimSpace(tech))
	for _, d := range techDocsRegistry {
		for _, k := range d.keys {
			if k == key {
				return d, true
			}
		}
	}
	return techDocs{}, false
}

// migrationSignal matches clarifications expressing a version change or migration
// so the skill can tell the agent to learn both the current and target versions.
var migrationSignal = regexp.MustCompile(`(?i)\b(migrat|upgrad|downgrad|moving from|move from|switch from|port from|from v?\d)`)

func detectMigration(cmd Command) bool {
	for _, c := range cmd.Clarifications {
		if migrationSignal.MatchString(c.Question) || migrationSignal.MatchString(c.Answer) {
			return true
		}
	}
	return false
}

// buildTechSkillName names the technologies playbook minted for the project.
func buildTechSkillName(appName string) string {
	appName = strings.TrimSpace(appName)
	if appName == "" {
		return "Tech Stack Mastery"
	}
	return fmt.Sprintf("%s — Tech Stack Mastery", appName)
}

// collectTechnologies gathers the technologies this project actually uses,
// merging the structured per-task tech with any well-known technologies named in
// the clarifications. Order is preserved and entries are deduped case-insensitively.
func collectTechnologies(cmd Command) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(name string) {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, name)
	}

	for _, t := range collectTechStack(cmd.Backlog) {
		add(t)
	}

	// Pick up well-known technologies mentioned only in the clarifications, using
	// word boundaries so prose ("the next step") doesn't produce false matches.
	for _, d := range techDocsRegistry {
		for _, k := range d.keys {
			if seen[strings.ToLower(d.name)] {
				break
			}
			// Skip keys that are common English words or contain regex-unfriendly
			// symbols — those are only trusted from the structured per-task tech.
			if len(k) < 3 || ambiguousProseKeys[k] || strings.ContainsAny(k, "+#") {
				continue
			}
			re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(k) + `\b`)
			matched := false
			for _, c := range cmd.Clarifications {
				if re.MatchString(c.Question) || re.MatchString(c.Answer) {
					matched = true
					break
				}
			}
			if matched {
				add(d.name)
				break
			}
		}
	}

	return out
}

// buildTechSkillContent writes a research-driven mastery playbook: for the stack
// this project uses, the agent gets deep doc links for known technologies and a
// directive to research anything else, plus migration and infra guidance. Returns
// "" when no technology is detected, so the caller can skip creating the skill.
func buildTechSkillContent(cmd Command) string {
	techs := collectTechnologies(cmd)
	if len(techs) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# Tech stack mastery — %s\n\n", strings.TrimSpace(cmd.Name)))
	sb.WriteString("Become an expert in this product's stack before writing code. Your memorized APIs may be outdated — ")
	sb.WriteString("study the official, current documentation for every technology below and verify versions, APIs and ")
	sb.WriteString("configuration against the live docs instead of guessing. The links are deep starting points; if one has ")
	sb.WriteString("moved, search the official docs for the current page.\n")

	sb.WriteString("\n## Technologies to master\n")
	for _, t := range techs {
		if d, ok := docsForTech(t); ok {
			sb.WriteString(fmt.Sprintf("- **%s**\n", t))
			for _, l := range d.links {
				sb.WriteString(fmt.Sprintf("  - %s: %s\n", l.label, l.url))
			}
		} else {
			sb.WriteString(fmt.Sprintf("- **%s** — find and study the official docs for the version this project uses.\n", t))
		}
	}

	sb.WriteString("\n## How to get expert in each\n")
	sb.WriteString("- Read the linked sections end to end (routing, auth, data, deployment) for the parts this product needs.\n")
	sb.WriteString("- Confirm exact APIs/signatures and configuration against the docs before using them — never rely on memory.\n")
	sb.WriteString("- When no version is given, target the latest stable release and pin to it.\n")
	sb.WriteString("- For anything not linked above, find the official docs and study them the same way.\n")

	if detectMigration(cmd) {
		sb.WriteString("\n## Versions & migration\n")
		sb.WriteString("- This project involves a version change/migration. Study BOTH the current and the target version, ")
		sb.WriteString("read the official migration/upgrade guide end to end, then apply the changes incrementally and re-verify against the docs.\n")
	}

	sb.WriteString("\n## Container & hostname naming (Docker)\n")
	sb.WriteString("- Names that become DNS hostnames (Compose services, containers, networks) must be DNS-safe: ")
	sb.WriteString("lowercase ASCII matching `[a-z0-9-]`, no accents or tildes (á, ñ, ü…), no spaces, no uppercase, ")
	sb.WriteString("and they cannot start or end with a hyphen.\n")
	sb.WriteString("- Slugify accented/spaced names before use (e.g. \"Configuración\" → `configuracion`), otherwise Docker DNS resolution between containers fails.\n")
	sb.WriteString("- Reference: https://docs.docker.com/compose/how-tos/networking/ and RFC 1123 hostname rules.\n")

	return strings.TrimSpace(sb.String())
}
