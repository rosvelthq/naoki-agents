package workbench

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// Template fixture: one marketplace scaffold.
type Template struct {
	PackageID    string
	Version      int
	Name         string
	Description  string
	Stacks       string // raw JSONB
	Naokifile    string
	Installation string // raw JSONB
}

func templates() []Template {
	return []Template{
		viteReact(),
		laravelStarter(),
		nextjsStarter(),
		expressAPI(),
		springBootStarter(),
		expoReactNative(),
	}
}

func viteReact() Template {
	return Template{
		PackageID:   "vite-react",
		Version:     1,
		Name:        "Vite + React",
		Description: "React 19 and TypeScript on Vite. The fastest web starter: the dev server is up in under a second, with hot reload in the preview.",
		Stacks:      `{"language": {"typescript": "5"}, "framework": {"react": "19", "vite": "6"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: vite-react-v1
IMAGE:
  NAME: naoki/vite-react
  BASE: node:22-alpine
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.web.port}:5173"
  CMD: ["sh"]
  ENVIRONMENT:
    VARIABLES:
      NODE_ENV: development
      NPM_CONFIG_FUND: "false"
      NPM_CONFIG_AUDIT: "false"
      NPM_CONFIG_UPDATE_NOTIFIER: "false"
  BUILD:
    - RUN: apk add --no-cache git
  VERIFY:
    - RUN: node --version
    - RUN: npm --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "512Mi"
    TIMEOUT: "30m"
  SCRIPTS:
    SETUP:
      - RUN: npm ci --prefer-offline || npm install
    RUN:
      - RUN: npm run dev
    CHECK:
      - RUN: npm run lint
    BUILD:
      - RUN: npm run build`,
		// The scaffold commits a lockfile (SETUP is a plain npm ci) and a
		// vite.config.ts that listens on all hosts and accepts the preview
		// proxy's Host header (Vite 6 rejects unknown hosts otherwise).
		Installation: `[{"run": "npx --yes create-vite@6 vite-scaffold --template react-ts && cp -a vite-scaffold/. . && rm -rf vite-scaffold && npm pkg set name=web && printf '%s\\n' \"import { defineConfig } from 'vite'\" \"import react from '@vitejs/plugin-react'\" \"\" \"// The dev server is reached through the Naoki preview proxy.\" \"export default defineConfig({\" \"  plugins: [react()],\" \"  server: { host: true, port: 5173, strictPort: true, allowedHosts: true },\" \"})\" > vite.config.ts && npm install --no-audit --no-fund", "timeout_seconds": 300}]`,
	}
}

func laravelStarter() Template {
	return Template{
		PackageID:   "laravel-starter",
		Version:     1,
		Name:        "Laravel Starter",
		Description: "PHP web application with Laravel 11, PHP 8.3, MySQL/PostgreSQL, Redis, queues, and mail support.",
		Stacks:      `{"language": {"php": "8.3"}, "framework": {"laravel": "11"}, "services": {"mysql": "8", "postgresql": "16", "redis": "7"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: laravel-starter-v1
IMAGE:
  NAME: naoki/laravel
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.laravel.port}:8000"
  CMD: ["sh"]
  ENVIRONMENT:
    ARGUMENTS:
      PHP_VERSION: "8.3"
    VARIABLES:
      COMPOSER_HOME: /tmp/composer
      COMPOSER_ALLOW_SUPERUSER: "1"
      PATH: /usr/sbin:/usr/bin:/sbin:/bin
  BUILD:
    - RUN: apk add --no-cache bash git curl unzip php83 php83-fpm php83-cli php83-common php83-openssl php83-mbstring php83-pdo php83-pdo_mysql php83-pdo_pgsql php83-xml php83-tokenizer php83-json php83-curl php83-zip php83-dom php83-session php83-ctype php83-fileinfo php83-pecl-redis composer
    - RUN: ln -sf /usr/bin/php83 /usr/bin/php
  VERIFY:
    - RUN: php --version
    - RUN: composer --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "1024Mi"
    TIMEOUT: "30m"
    VARIABLES:
      APP_ENV: local
      APP_DEBUG: "true"
      APP_URL: "${nki.service.laravel.url:-http://localhost:8000}"
      DB_CONNECTION: "${DB_CONNECTION:-mysql}"
      DB_HOST: "${DB_HOST:-127.0.0.1}"
      DB_PORT: "${DB_PORT:-3306}"
      DB_DATABASE: "${DB_DATABASE:-laravel}"
      DB_USERNAME: "${DB_USERNAME:-root}"
      CACHE_DRIVER: "${CACHE_DRIVER:-redis}"
      SESSION_DRIVER: "${SESSION_DRIVER:-redis}"
      QUEUE_CONNECTION: "${QUEUE_CONNECTION:-redis}"
      REDIS_HOST: "${REDIS_HOST:-127.0.0.1}"
      REDIS_PORT: "${REDIS_PORT:-6379}"
      MAIL_MAILER: "${MAIL_MAILER:-log}"
      MAIL_HOST: "${MAIL_HOST:-127.0.0.1}"
      MAIL_PORT: "${MAIL_PORT:-1025}"
      FILESYSTEM_DISK: "${FILESYSTEM_DISK:-local}"
      LOG_CHANNEL: "${LOG_CHANNEL:-stack}"
      LOG_LEVEL: "${LOG_LEVEL:-debug}"
  SCRIPTS:
    SETUP:
      - RUN: composer install --no-interaction --prefer-dist --no-progress --ignore-platform-reqs
      - RUN: test -f .env || cp .env.example .env
      - RUN: php artisan key:generate
    RUN:
      - RUN: php artisan serve --host=0.0.0.0 --port=8000
    TEST:
      - RUN: php artisan test
    CHECK:
      - RUN: php artisan pint --test`,
		Installation: `[{"run": "composer create-project laravel/laravel /tmp/laravel-scaffold --prefer-dist --no-interaction --no-progress --no-install --no-scripts && cp -a /tmp/laravel-scaffold/. . && rm -rf /tmp/laravel-scaffold", "timeout_seconds": 300}]`,
	}
}

func nextjsStarter() Template {
	return Template{
		PackageID:   "nextjs-starter",
		Version:     1,
		Name:        "Next.js Starter",
		Description: "Full-stack React application with Next.js 14, TypeScript, Tailwind CSS, and API routes.",
		Stacks:      `{"language": {"typescript": "5"}, "framework": {"nextjs": "14", "react": "18"}, "styling": {"tailwind": "3"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: nextjs-starter-v1
IMAGE:
  NAME: naoki/nextjs
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.web.port}:3000"
  CMD: ["sh"]
  ENVIRONMENT:
    ARGUMENTS:
      NODE_VERSION: "22"
    VARIABLES:
      NODE_ENV: development
      PATH: /usr/sbin:/usr/bin:/sbin:/bin
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm
  VERIFY:
    - RUN: node --version
    - RUN: npm --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "1024Mi"
    TIMEOUT: "30m"
    VARIABLES:
      NODE_ENV: "${NODE_ENV:-development}"
      NEXT_PUBLIC_API_URL: "${NEXT_PUBLIC_API_URL:-http://localhost:3000/api}"
      NEXT_PUBLIC_APP_URL: "${nki.service.web.url:-http://localhost:3000}"
      DATABASE_URL: "${DATABASE_URL:-postgresql://localhost:5432/nextjs}"
      NEXTAUTH_URL: "${nki.service.web.url:-http://localhost:3000}"
      NEXTAUTH_SECRET: "${NEXTAUTH_SECRET:-change-me-in-production}"
      LOG_LEVEL: "${LOG_LEVEL:-debug}"
  SCRIPTS:
    SETUP:
      - RUN: npm install
    RUN:
      - RUN: npm run dev
    TEST:
      - RUN: npm test
    CHECK:
      - RUN: npm run lint
    BUILD:
      - RUN: npm run build`,
		Installation: `[{"run": "npx --yes create-next-app@latest /tmp/nextjs-scaffold --typescript --eslint --tailwind --src-dir --app --no-import-alias --no-turbopack && cp -a /tmp/nextjs-scaffold/. . && rm -rf /tmp/nextjs-scaffold", "timeout_seconds": 300}]`,
	}
}

func expressAPI() Template {
	return Template{
		PackageID:   "express-api",
		Version:     1,
		Name:        "Express API",
		Description: "Minimal REST API with Express 4, TypeScript, structured project layout, and database-ready configuration.",
		Stacks:      `{"language": {"typescript": "5"}, "framework": {"express": "4"}, "runtime": {"nodejs": "22"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: express-api-v1
IMAGE:
  NAME: naoki/express
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.api.port}:3000"
  CMD: ["sh"]
  ENVIRONMENT:
    ARGUMENTS:
      NODE_VERSION: "22"
    VARIABLES:
      NODE_ENV: development
      PATH: /usr/sbin:/usr/bin:/sbin:/bin
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm
  VERIFY:
    - RUN: node --version
    - RUN: npm --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "512Mi"
    TIMEOUT: "30m"
    VARIABLES:
      NODE_ENV: "${NODE_ENV:-development}"
      PORT: "${PORT:-3000}"
      APP_URL: "${nki.service.api.url:-http://localhost:3000}"
      DATABASE_URL: "${DATABASE_URL:-postgresql://localhost:5432/express}"
      JWT_SECRET: "${JWT_SECRET:-change-me-in-production}"
      JWT_EXPIRES_IN: "${JWT_EXPIRES_IN:-7d}"
      LOG_LEVEL: "${LOG_LEVEL:-debug}"
      CORS_ORIGIN: "${CORS_ORIGIN:-*}"
      RATE_LIMIT_WINDOW_MS: "${RATE_LIMIT_WINDOW_MS:-900000}"
      RATE_LIMIT_MAX: "${RATE_LIMIT_MAX:-100}"
  SCRIPTS:
    SETUP:
      - RUN: npm install
      - RUN: npx tsc --noEmit
    RUN:
      - RUN: npm run dev
    TEST:
      - RUN: npm test
    CHECK:
      - RUN: npm run lint`,
		Installation: `[{"run": "npm init -y && npm install express && npm install -D typescript @types/express @types/node ts-node tsx && npx --yes tsc --init --target ES2022 --module commonjs --outDir dist --rootDir src --esModuleInterop --strict --resolveJsonModule --declaration --verbatimModuleSyntax false && mkdir -p src && cat > src/index.ts << 'NAOKI_EOF'\nimport express from \"express\";\n\nconst app = express();\nconst port = process.env.PORT || 3000;\n\napp.use(express.json());\n\napp.get(\"/\", (_req, res) => {\n  res.json({ status: \"ok\" });\n});\n\napp.listen(port, () => {\n  console.log(\"Server listening on port \" + port);\n});\nNAOKI_EOF", "timeout_seconds": 180}]`,
	}
}

func springBootStarter() Template {
	return Template{
		PackageID:   "spring-boot-starter",
		Version:     1,
		Name:        "Spring Boot Starter",
		Description: "Production-ready Java application with Spring Boot 3.4, Gradle, Java 21, PostgreSQL, and Redis.",
		Stacks:      `{"language": {"java": "21"}, "framework": {"spring-boot": "3.4"}, "build": {"gradle": "8"}, "services": {"postgresql": "16", "redis": "7"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: spring-boot-starter-v1
IMAGE:
  NAME: naoki/spring-boot
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.backend.port}:8080"
  CMD: ["sh"]
  ENVIRONMENT:
    ARGUMENTS:
      JAVA_VERSION: "21"
    VARIABLES:
      JAVA_HOME: /usr/lib/jvm/java-21-openjdk
      PATH: /usr/lib/jvm/java-21-openjdk/bin:/usr/sbin:/usr/bin:/sbin:/bin
  BUILD:
    - RUN: apk add --no-cache bash git curl unzip openjdk21-jdk
  VERIFY:
    - RUN: java --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "2"
    MEMORY: "2048Mi"
    TIMEOUT: "30m"
    VARIABLES:
      SPRING_PROFILES_ACTIVE: "${SPRING_PROFILES_ACTIVE:-development}"
      SERVER_PORT: "${SERVER_PORT:-8080}"
      APP_PUBLIC_URL: "${nki.service.backend.url:-http://localhost:8080}"
      SPRING_DATASOURCE_URL: "${SPRING_DATASOURCE_URL:-jdbc:postgresql://localhost:5432/app}"
      SPRING_DATASOURCE_USERNAME: "${SPRING_DATASOURCE_USERNAME:-postgres}"
      SPRING_DATASOURCE_DRIVER: "${SPRING_DATASOURCE_DRIVER:-org.postgresql.Driver}"
      SPRING_REDIS_HOST: "${SPRING_REDIS_HOST:-localhost}"
      SPRING_REDIS_PORT: "${SPRING_REDIS_PORT:-6379}"
      SPRING_JPA_HIBERNATE_DDL_AUTO: "${SPRING_JPA_HIBERNATE_DDL_AUTO:-validate}"
      SPRING_JPA_SHOW_SQL: "${SPRING_JPA_SHOW_SQL:-false}"
      LOGGING_LEVEL_ROOT: "${LOGGING_LEVEL_ROOT:-INFO}"
      MANAGEMENT_ENDPOINTS_WEB_EXPOSURE_INCLUDE: "${MANAGEMENT_ENDPOINTS_WEB_EXPOSURE_INCLUDE:-health,info,metrics}"
  SCRIPTS:
    SETUP:
      - RUN: ./gradlew build -x test
    RUN:
      - RUN: ./gradlew bootRun
    TEST:
      - RUN: ./gradlew test
    CHECK:
      - RUN: ./gradlew check`,
		Installation: `[{"run": "curl -fsSL -H \"User-Agent: curl/8\" --retry 3 --connect-timeout 15 \"https://start.spring.io/starter.zip?type=gradle-project&language=java&groupId=com.example&artifactId=app&javaVersion=21&dependencies=web,actuator,devtools,data-jpa,postgresql,data-redis,validation\" -o /tmp/starter.zip && unzip -qo /tmp/starter.zip && rm /tmp/starter.zip", "timeout_seconds": 300}]`,
	}
}

func expoReactNative() Template {
	return Template{
		PackageID:   "expo-react-native",
		Version:     1,
		Name:        "Expo React Native",
		Description: "Cross-platform mobile application with Expo SDK 54, React Native, TypeScript, and file-based routing via Expo Router.",
		Stacks:      `{"language": {"typescript": "5"}, "framework": {"expo": "54", "react-native": "0.81", "react": "19.1"}, "routing": {"expo-router": "6"}}`,
		Naokifile: `COMPILER: "1.0"
TAG: expo-react-native-v1
IMAGE:
  NAME: naoki/expo
  BASE: alpine:3.20
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.mobile.port}:8081"
  CMD: ["sh"]
  ENVIRONMENT:
    ARGUMENTS:
      NODE_VERSION: "22"
    VARIABLES:
      NODE_ENV: development
      PATH: /usr/sbin:/usr/bin:/sbin:/bin
  BUILD:
    - RUN: apk add --no-cache bash git nodejs npm
  VERIFY:
    - RUN: node --version
    - RUN: npm --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "1024Mi"
    TIMEOUT: "30m"
    VARIABLES:
      NODE_ENV: "${NODE_ENV:-development}"
      EXPO_PUBLIC_API_URL: "${nki.service.mobile.url:-http://localhost:3000}"
      EXPO_PUBLIC_APP_ENV: "${EXPO_PUBLIC_APP_ENV:-development}"
  SCRIPTS:
    SETUP:
      - RUN: npm install
    RUN:
      - RUN: npx expo start --tunnel
    TEST:
      - RUN: npm test
    CHECK:
      - RUN: npm run lint
    BUILD:
      - RUN: npx expo export`,
		// create-expo-app initialises its own git repo; remove it so the
		// REPOSITORY_INITIALIZATION pipeline starts from a clean slate.
		Installation: `[{"run": "npx --yes create-expo-app@latest /tmp/expo-scaffold --template blank-typescript && cp -a /tmp/expo-scaffold/. . && rm -rf /tmp/expo-scaffold && rm -rf .git", "timeout_seconds": 300}]`,
	}
}

// ensureTemplates inserts the marketplace template catalog into vcs_templates.
// Idempotent on (package_id, version) — re-running is a no-op.
func ensureTemplates(ctx context.Context, deps *wiring.Deps) error {
	if _, err := deps.DB.ExecContext(ctx,
		`CREATE UNIQUE INDEX IF NOT EXISTS vcs_templates_package_version_unique
		 ON vcs_templates (package_id, version)`,
	); err != nil {
		return fmt.Errorf("create unique index: %w", err)
	}

	for _, t := range templates() {
		_, err := deps.DB.ExecContext(ctx,
			`INSERT INTO vcs_templates
				(package_id, version, name, description, stacks, naokifile, installation, published_at, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7::jsonb, now(), now(), now())
			 ON CONFLICT (package_id, version) DO UPDATE SET
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				stacks = EXCLUDED.stacks,
				naokifile = EXCLUDED.naokifile,
				installation = EXCLUDED.installation,
				updated_at = now()`,
			t.PackageID, t.Version, t.Name, t.Description, t.Stacks, t.Naokifile, t.Installation,
		)
		if err != nil {
			return fmt.Errorf("template %s v%d: %w", t.PackageID, t.Version, err)
		}
	}
	return nil
}
