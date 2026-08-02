package library

import (
	"context"
	"encoding/base64"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// DefaultGitignore is what the first commit gets when the scaffold produced no
// .gitignore of its own.
//
// Initialization installs dependencies before it commits, and the commit is a
// `git add -A`, so without this file the dependency tree becomes repository
// content: an express-api repo shipped node_modules/ in "Initial commit from
// Naoki template", and the first agent to touch it opened a pull request of
// 3548 files and +277k lines over a 14-line change. Nobody can review that, and
// every later clone and workspace pays for it.
//
// It is deliberately broad rather than per-stack. This is the fallback for a
// scaffold that told us nothing, so it covers the dependency and build
// directories of every template we ship plus the ones we don't yet, and it errs
// toward ignoring: a file wrongly left out is one `git add -f` away, while a
// dependency tree wrongly committed is rewritten history.
const DefaultGitignore = `# Written by Naoki because this template's scaffold shipped no .gitignore.
# Adjust it — it is ordinary repository content from here on.

# Dependencies
node_modules/
vendor/
.pnpm-store/
.yarn/
bower_components/
.venv/
venv/
__pycache__/
*.py[cod]

# Build output
dist/
build/
out/
target/
.next/
.nuxt/
.expo/
.gradle/
*.class
*.jar
*.war

# Local environment and secrets
.env
.env.*
!.env.example
*.pem
*.key

# Logs and caches
*.log
npm-debug.log*
yarn-error.log*
.cache/
coverage/

# Editors and OS
.idea/
.vscode/
.DS_Store
Thumbs.db
`

// EnsureGitignore writes [DefaultGitignore] unless the scaffold already left
// one in place. A template that ships its own — create-next-app, composer, the
// Spring initializr — knows its stack better than this file does, so it wins.
func EnsureGitignore(ctx context.Context, env output.Environment, workdir string) (output.ExecResult, error) {
	encoded := base64.StdEncoding.EncodeToString([]byte(DefaultGitignore))
	return env.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf(
			"[ -f .gitignore ] || (echo %s | base64 -d > .gitignore)", encoded,
		)},
		workdir,
	)
}
