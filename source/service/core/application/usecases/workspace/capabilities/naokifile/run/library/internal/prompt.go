package internal

import (
	"fmt"
	"strings"

	helpers "naokiagents/service/core/application/usecases/workspace/library"
)

// naokifileSchemaRules is shared with propose_naokifile — keep in sync on format changes.
const naokifileSchemaRules = `NAOKIFILE schema v2 (YAML in set_naokifile.naokifile_yaml):
  COMPILER: "1.0"   (required)
  TAG: <short id [a-zA-Z0-9._-]+ — NOT owner/repo, NOT :latest>
  IMAGE:
    NAME: <short name>
    BASE: <OCI base matching evidence>
    WORKDIR: <absolute path>
    CMD: [<process the image should run as PID1>]   (optional; required when the guest must keep a daemon)
    PORTS: ["<port RUN listens on>"]   (first entry = the preview port; default "8080")
    ENVIRONMENT:      (optional)
      ARGUMENTS: { <build-time names> }
      VARIABLES: { <baked env defaults> }
    BUILD:            (required NScript, ≥1 action)
      - RUN: "<layer-only: apk/apt install — NO app package managers here>"
    VERIFY:           (optional NScript)
      - RUN: "<image probe for tools SETUP will call — NOT app tests>"
  WORKFLOWS:
    ENVIRONMENT:      (optional)
      CPU / MEMORY / TIMEOUT: scheduler hints (raise when evidence needs heavy daemons)
      VARIABLES: { <runtime defaults with ${VAR:-default}> }
    SCRIPTS:
      SETUP:          (required NScript, ≥1 action)
        - RUN: "<bootstrap the repo the way its own docs/scripts do>"
      RUN:            (required NScript, ≥1 action)
        - RUN: "<default run command from evidence>"

NScript actions: RUN, SET (NAME=value), STEP { LABEL, ACTIONS }, PARALLEL { LABEL, ACTIONS }.
Secrets are not declared in NAOKIFILE — configure them in the project vault.

Rules:
  - TAG and IMAGE.NAME are short identifiers (use suggested values below).
  - IMAGE.BUILD/VERIFY run with NO repo checkout; only SETUP/RUN see /workspace.
  - Never put npm install / pip install / go mod download under IMAGE.BUILD.
  - One command per RUN unless apt/apk cache-bust idiom.
  - UPPERCASE structural keys. No ARGS, ENVS, RUNTIME, or SECRETS keys.
  - IMAGE.BUILD must install curl (or wget): smoke downloads the repository with it.
  - Platform values, interpolated at boot: name a routed service in IMAGE.PORTS as
    "${nki.service.<slug>.port}:<container port>"; then ${nki.service.<slug>.url} is
    its public preview URL, usable in WORKFLOWS.ENVIRONMENT.VARIABLES with a fallback
    ("${nki.service.<slug>.url:-http://localhost:<port>}"). Use it when the project
    must know its own public origin (allowed hosts or origins, absolute URLs).`

// servePreviewRules: the preview is a browser tab on the first IMAGE.PORTS port.
// Smoke starts RUN and fails unless that port listens on all interfaces. Capability
// only — no stack or tool recipes here (those belong in memory, not in code).
const servePreviewRules = `Serve the preview — RUN is what the user sees in a browser tab:

1. RUN starts the project's long-running process in the foreground and must keep
   running. Placeholders that exit or only sleep fail: smoke starts RUN and waits
   until something listens on the preview port.

2. The preview port is the FIRST entry of IMAGE.PORTS (default "8080"); the
   platform exports it as $PORT. Prefer the port the project already uses (from
   its scripts, config and docs) and declare it in IMAGE.PORTS. When the repo holds
   several apps, serve the one a user would open.

3. The process must listen on all interfaces, not only on localhost: the preview
   reaches it from outside the guest. Find how this project chooses its host and
   port (flags, env, config) in its own evidence. Smoke feedback lists the ports
   that were listening and whether they were loopback-only.

4. A project with no HTTP interface still needs something on $PORT that lets a
   person see and use it from a browser. Decide what that is from the evidence of
   what the project is.`

// investigateAssertRules teaches capability without preferred stacks or recipes.
const investigateAssertRules = `Investigate, then assert — do not prefer a stack:

1. Inventory how this repo is actually run. Read compose files, Dockerfiles,
   package manifests, Makefiles, READMEs, supabase/ config, and scripts. Name
   every runtime dependency the project assumes (language runtime, CLIs, and
   services such as databases, caches, or local stacks). Do not invent services
   that are not evidenced.

2. Classify each service dependency by evidence — do not default to containers:
   - Host/package evidence (distro package lists, service manager units,
     brew/formula files, READMEs that say install on the machine, scripts that
     start service binaries on localhost) → IMAGE.BUILD installs those packages;
     SETUP starts them the way the repo does. Do not introduce a container engine.
   - Compose / Dockerfile / local stack CLI / "requires a container engine"
     evidence → put that engine in IMAGE (and IMAGE.CMD when the daemon must
     stay up); SETUP uses the project's own compose/CLI path.
   Mixed repos: follow each dependency's own evidence. Never assume a database,
   cache, or local BaaS must run as a container.

3. Decide what must already be true inside the image before SETUP runs. If the
   project's own bootstrap needs a container engine, a daemon, or a CLI, those
   tools belong in IMAGE.BUILD/VERIFY (and IMAGE.CMD when a daemon must stay up
   across SETUP/RUN). Application installs stay in SETUP.

4. Prefer the project's own commands over invented ones. If evidence says
   compose / a host bootstrap script / a service binary starts the deps, SETUP
   should use that path — not a hand-rolled substitute — unless set_naokifile
   feedback proves it impossible.

5. Assert with set_naokifile. SUCCESS is the only proof. On retryable_failure,
   read status/phase/message (and smoke log_tail): missing binary, refused
   connection, and unhealthy deps are evidence to fix IMAGE or SETUP, not to
   guess a different preferred base image.

6. Do not copy a canned skeleton. BASE, BUILD, CMD, CPU/MEMORY, and SETUP must
   follow this repository's evidence and the last failure feedback.`

// BuildSystemPrompt is the agent-loop system message for NAOKIFILE authoring.
func BuildSystemPrompt(repoKey, branch, repoShortName string, volatile []byte, workspace string) string {
	suggested := helpers.SanitizeIdent(repoShortName)
	if suggested == "" {
		suggested = "app"
	}

	var b strings.Builder
	b.WriteString(`You are Naoki, an expert infrastructure engineer. Write a NAOKIFILE that builds a Pod-compatible OCI image for this repository.

Use tools with "workspace":"`)
	b.WriteString(workspace)
	b.WriteString(`" for repository access.
- list_dir, read_file, grep — explore the repo
- shell_run — quick checks in /workspace
- set_naokifile — submit full NAOKIFILE YAML; tool persists, builds, verifies, smokes, and publishes
- give_up — only when the repo is truly impossible

Workflow:
  1. Investigate runtime and service dependencies from repository evidence.
  2. Call set_naokifile with a complete YAML document derived from that evidence.
  3. On retryable_failure, read status/phase/message (and smoke log_tail) and call set_naokifile again with fixes.
  4. SUCCESS from set_naokifile ends the job — do not call give_up after success.

`)
	b.WriteString(investigateAssertRules)
	b.WriteString("\n\n")
	b.WriteString(servePreviewRules)
	b.WriteString("\n\n")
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
	b.WriteString(fmt.Sprintf("\nDocument shape only (fill every field from evidence — do not treat values as a preference):\n```yaml\nCOMPILER: \"1.0\"\nTAG: %s\nIMAGE:\n  NAME: %s\n  BASE: <from evidence>\n  WORKDIR: <absolute path>\n  PORTS: [\"<preview port from evidence>\"]\n  BUILD:\n    - RUN: <system packages/tools SETUP will need>\n  VERIFY:\n    - RUN: <probe those tools>\nWORKFLOWS:\n  SCRIPTS:\n    SETUP:\n      - RUN: <project bootstrap from evidence>\n    RUN:\n      - RUN: <long-running web process on $PORT, bound to 0.0.0.0>\n```\n", suggested, suggested))
	return b.String()
}

// PriorFailureSection is appended to the system prompt when the existing
// NAOKIFILE failed its last evaluation, so the agent starts from the cause.
func PriorFailureSection(failure string) string {
	failure = strings.TrimSpace(failure)
	if failure == "" {
		return ""
	}
	if len(failure) > 2000 {
		failure = failure[len(failure)-2000:]
	}
	return "\nThe existing NAOKIFILE failed its last evaluation:\n```\n" + failure +
		"\n```\nFix the cause and submit the corrected NAOKIFILE with set_naokifile.\n"
}
