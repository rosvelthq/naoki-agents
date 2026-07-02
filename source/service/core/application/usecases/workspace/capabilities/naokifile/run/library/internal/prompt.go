package internal

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/usecases/workspace/library"
)

// naokifileSchemaRules is shared with propose_naokifile — keep in sync on format changes.
const naokifileSchemaRules = `NAOKIFILE schema v2 (YAML in set_naokifile.naokifile_yaml):
  COMPILER: "1.0"   (required)
  TAG: <short id [a-zA-Z0-9._-]+ — NOT owner/repo, NOT :latest>
  IMAGE:
    NAME: <short name, e.g. "my-app">
    BASE: <OCI base, e.g. "node:20-alpine">
    WORKDIR: <absolute path, e.g. "/app">
    ENVIRONMENT:      (optional)
      ARGUMENTS: { <build-time names> }
      VARIABLES: { <baked env defaults> }
    BUILD:            (required NScript, ≥1 action)
      - RUN: "<layer-only: apk/apt install — NO npm/pip/go mod here>"
    VERIFY:           (optional NScript)
      - RUN: "<image probe: node --version — NOT npm test>"
  WORKFLOWS:
    ENVIRONMENT:      (optional)
      CPU / MEMORY / TIMEOUT: scheduler hints
      VARIABLES: { <runtime defaults with ${VAR:-default}> }
    SCRIPTS:
      SETUP:          (required NScript, ≥1 action)
        - RUN: "<repo bootstrap: npm ci, composer install, etc.>"
      RUN:            (required NScript, ≥1 action)
        - RUN: "<default run command>"

NScript actions: RUN, SET (NAME=value), STEP { LABEL, ACTIONS }, PARALLEL { LABEL, ACTIONS }.
Secrets are not declared in NAOKIFILE — configure them in the project vault.

Rules:
  - TAG and IMAGE.NAME are short identifiers (use suggested values below).
  - IMAGE.BUILD/VERIFY run with NO repo checkout; only SETUP/RUN see /workspace.
  - Never put npm install / pip install / go mod download under IMAGE.BUILD.
  - One command per RUN unless apt/apk cache-bust idiom.
  - UPPERCASE structural keys. No ARGS, ENVS, RUNTIME, or SECRETS keys.
  - Sparse repos (README only): SETUP/RUN may be echo placeholders.`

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
	b.WriteString(fmt.Sprintf("\nExample skeleton (adapt BASE/BUILD/SETUP/RUN to this repo):\n```yaml\nCOMPILER: \"1.0\"\nTAG: %s\nIMAGE:\n  NAME: %s\n  BASE: node:20-alpine\n  WORKDIR: /app\n  BUILD:\n    - RUN: apk add --no-cache git\n  VERIFY:\n    - RUN: node --version\nWORKFLOWS:\n  SCRIPTS:\n    SETUP:\n      - RUN: npm ci\n    RUN:\n      - RUN: npm run dev\n```\n", suggested, suggested))
	return b.String()
}
