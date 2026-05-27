package internal

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/usecases/workspace/helpers"
)

// naokifileSchemaRules is shared with propose_naokifile — keep in sync on format changes.
const naokifileSchemaRules = `NAOKIFILE schema (YAML in set_naokifile.naokifile_yaml):
  COMPILER: "1.0"   (required)
  TAG: <short id matching [a-zA-Z0-9._-]+ only — NOT owner/repo, NOT :latest>
  IMAGE:
    NAME: <short name, e.g. "my-app" — same charset as TAG>
    BASE: <OCI base, e.g. "node:20-alpine">
    WORKDIR: <absolute path, e.g. "/app">
    BUILD:          (required, ≥1 step)
      - RUN: "<layer-only: apk/apt install toolchain — NO npm/pip/go mod here>"
    VERIFY:         (optional)
      - RUN: "<image probe: node --version, which git — NOT npm test>"
  WORKFLOWS:
    SCRIPTS:
      SETUP:        (required, ≥1 step)
        - RUN: "<repo bootstrap: npm ci, composer install, etc.>"

Rules:
  - TAG and IMAGE.NAME are short identifiers (use the suggested values below).
  - IMAGE.BUILD/VERIFY run with NO repo checkout; only SETUP sees /workspace.
  - Never put npm install / pip install / go mod download under IMAGE.BUILD.
  - One command per RUN unless apt/apk cache-bust idiom (update && install && rm lists).
  - UPPERCASE structural keys (COMPILER, TAG, IMAGE, WORKFLOWS).
  - Sparse repos (README only): SETUP may be a single echo placeholder.`

// BuildSystemPrompt is the agent-loop system message for NAOKIFILE authoring.
func BuildSystemPrompt(repoKey, branch, repoShortName string, volatile []byte, workspace string) string {
	suggested := helpers.SanitizeIdent(repoShortName)
	if suggested == "" {
		suggested = "app"
	}

	var b strings.Builder
	b.WriteString(`You are Naoki, an expert infrastructure engineer. Write a NAOKIFILE that builds a Docker image for this repository.

Use tools with "workspace":"`)
	b.WriteString(workspace)
	b.WriteString(`" for repository access.
- list_dir, read_file, grep — explore the repo
- shell_run — quick checks in /workspace
- set_naokifile — submit full NAOKIFILE YAML; tool persists, builds, verifies, smokes, and publishes
- give_up — only when the repo is truly impossible

Workflow:
  1. Explore manifests (package.json, go.mod, etc.) before guessing BASE/BUILD/SETUP.
  2. Call set_naokifile with a complete YAML document.
  3. On retryable_failure, read status/phase/message (and smoke log_tail) and call set_naokifile again with fixes.
  4. SUCCESS from set_naokifile ends the job — do not call give_up after success.

`)
	b.WriteString(naokifileSchemaRules)
	b.WriteString("\n\nSuggested TAG and IMAGE.NAME: ")
	b.WriteString(suggested)
	b.WriteString("\n\nRepository: ")
	b.WriteString(repoKey)
	b.WriteString("\nBranch: ")
	b.WriteString(branch)
	b.WriteString("\nCloned to: /workspace\n")
	if len(volatile) > 0 {
		b.WriteString("\nExisting NAOKIFILE:\n```yaml\n")
		b.Write(volatile)
		b.WriteString("\n```\n")
	}
	b.WriteString(fmt.Sprintf("\nExample skeleton (adapt BASE/BUILD/SETUP to this repo):\n```yaml\nCOMPILER: \"1.0\"\nTAG: %s\nIMAGE:\n  NAME: %s\n  BASE: node:20-alpine\n  WORKDIR: /app\n  BUILD:\n    - RUN: apk add --no-cache git\n  VERIFY:\n    - RUN: node --version\nWORKFLOWS:\n  SCRIPTS:\n    SETUP:\n      - RUN: npm ci\n```\n", suggested, suggested))
	return b.String()
}
