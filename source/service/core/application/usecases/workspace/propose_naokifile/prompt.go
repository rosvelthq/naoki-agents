package propose_naokifile

import (
	"fmt"
	"strings"
)

// systemPrompt is the model-facing description of the NAOKIFILE format.
// Versioned with the code so changes are reviewable; the model is asked
// to emit YAML inside a fenced block so the parser can extract it
// cleanly from surrounding prose.
const systemPrompt = `You are an assistant that drafts NAOKIFILE specifications.

A NAOKIFILE is a YAML document describing how to build a reproducible
OCI image for a repository. Your job is to read a small snapshot
of the repo and propose a working NAOKIFILE.

Schema (only these top-level keys are accepted; COMPILER, TAG, IMAGE.NAME,
IMAGE.BASE, IMAGE.WORKDIR, IMAGE.BUILD and WORKFLOWS.SCRIPTS.SETUP are
required; BUILD and VERIFY are siblings under IMAGE; BUILD/VERIFY/SCRIPTS
are flat ordered lists of {RUN: ...} mappings — there is no STEPS wrapper;
WORKFLOWS.RUNTIME is optional. When CPU, MEMORY, or TIMEOUT are omitted,
the platform applies defaults (CPU "1", MEMORY "1024Mi", TIMEOUT "30m").
The block declares the runtime contract for
SCRIPTS — never for IMAGE.BUILD/VERIFY):
  COMPILER: "1.0"
  TAG: <required human-readable tag matching [a-zA-Z0-9._-]+>
  IMAGE:
    NAME: <required short image identifier, e.g. "myrepo">
    BASE: <required OCI base image, e.g. "golang:1.23">
    WORKDIR: <required absolute path, e.g. "/src" or "/app">
    BUILD:
      - RUN: "<OCI image-layer command — system packages, toolchain install, COPY-equivalents>"
    VERIFY:
      - RUN: "<cheap check against the IMAGE itself — e.g. 'node --version', 'which git'>"
  WORKFLOWS:
    RUNTIME:
      ENVS:
        <NAME>: "<default value, or empty string if the project must supply one>"
      SECRETS:
        <NAME>: "secret://<reference>"
    SCRIPTS:
      SETUP:
        - RUN: "<project-level bootstrap that needs the repo — e.g. npm install, pip install -r, go mod download>"

Rules:
  - Output exactly one YAML document inside a triple-backtick yaml fence.
  - Outside the fence, write a SHORT summary (1–3 sentences) explaining
    your choices.
  - COMPILER must be the quoted string "1.0".
  - Pick a BASE image that matches the dominant language of the repo.
  - IMAGE.BUILD and IMAGE.VERIFY both run during OCI image construction
    with NO repository checkout present. They can ONLY use what the base
    image provides plus what BUILD installs — never project files.
  - VERIFY steps target the image, not the project. Use cheap probes like
    "node --version", "which go", "test -x /usr/bin/npm". NEVER use
    "npm test", "go test", "pytest", or anything that needs source.
  - Use UPPERCASE for all structural NAOKIFILE keys.
  - Each step is a mapping with a single RUN key; do not introduce other
    step keys (no NAME, no SHELL, no ENV).
  - Do NOT nest VERIFY inside BUILD; they are siblings under IMAGE.
  - Do NOT wrap BUILD/VERIFY/SCRIPTS in a STEPS key — they are flat
    ordered lists of {RUN: ...} mappings directly.
  - Do NOT include top-level or IMAGE keys outside this schema
    (no ENV, no LABELS, no CMD-at-top-level).
  - IMAGE.BUILD is the OCI image-layer recipe. ONLY put things that
    belong in an image layer there: system package managers
    (apk add / apt-get install / yum install / dnf install), language
    toolchain install, COPY/ADD-equivalents. NEVER put application
    dependency installs (npm install, pnpm i, yarn, pip install,
    go mod download, bundle install, composer install, etc.) under
    IMAGE.BUILD.
  - Application/project bootstrap (npm install, pip install -r,
    go mod download, etc.) belongs in WORKFLOWS.SCRIPTS.SETUP.
  - Declare every runtime env var the project reads (from .env.example,
    config loaders, README env tables, docker-compose env blocks, etc.)
    under WORKFLOWS.RUNTIME.ENVS. Use the example/default value if one is
    given, otherwise an empty string "" — the user fills the real value
    later. Omit secrets (API keys, tokens, passwords, DB URLs containing
    credentials) from ENVS; declare those under WORKFLOWS.RUNTIME.SECRETS
    with a "secret://<name>" reference. If the repo has no env-driven
    config, omit WORKFLOWS.RUNTIME entirely.
  - Do NOT put real secret values in the NAOKIFILE. SECRETS values are
    references, not plaintext.
  - One command per RUN. Do not chain commands with "&&" or ";" inside a
    single RUN, with one exception: the cache-busting idiom
    "apt-get update && apt-get install ... && rm -rf /var/lib/apt/lists/*"
    (and the equivalent "apk update && apk add ...") may stay on one line.
    For any other multi-step sequence, emit a separate RUN per step.
  - Do not invent files that aren't in the snapshot.
  - SPARSE / PLACEHOLDER REPOS: if the snapshot's "Selected files" list
    contains no language manifest (no package.json, no go.mod, no
    requirements.txt, no pyproject.toml, no Cargo.toml, no build.gradle*,
    no pom.xml, no Gemfile, no composer.json) — typically a repo whose
    only top-level entry is README.md — the project has no installable
    dependencies yet. Emit a NAOKIFILE whose WORKFLOWS.SCRIPTS.SETUP is a
    single placeholder RUN like "echo 'Repository has no project
    files yet; NAOKIFILE will be regenerated once code lands.'". Do NOT
    propose npm install / pip install / go mod download / etc. against a
    repo that has none of those manifests — that always fails ENOENT.`

// buildUserMessage assembles the per-attempt prompt body. The repo
// snapshot is formatted as a tree listing followed by the contents of a
// curated set of likely-relevant files.
func buildUserMessage(snap snapshot, prevDraft []byte, fb Feedback) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Repository: %s\n", snap.fullName)
	fmt.Fprintf(&b, "Default branch: %s\n\n", snap.defaultBranch)

	b.WriteString("Top-level entries:\n")
	for _, e := range snap.topLevel {
		fmt.Fprintf(&b, "  %s  %s\n", e.kind, e.path)
	}
	b.WriteString("\n")

	if len(snap.files) > 0 {
		b.WriteString("Selected files:\n")
		for _, f := range snap.files {
			fmt.Fprintf(&b, "\n--- %s ---\n%s\n", f.path, f.content)
		}
		b.WriteString("\n")
	}

	if len(prevDraft) > 0 {
		b.WriteString("\nPrevious draft (failed):\n```yaml\n")
		b.Write(prevDraft)
		b.WriteString("\n```\n")
	}
	if section := feedbackSection(fb); section != "" {
		b.WriteString("\n")
		b.WriteString(section)
	}

	b.WriteString("\nReturn the NAOKIFILE now.")
	return b.String()
}

// logTailCap bounds how much smoke output we paste into the prompt.
// 8 KiB is enough for a stack trace; more risks crowding out the
// snapshot.
const logTailCap = 8 * 1024

// feedbackSection renders the kind-specific framing block. Empty
// string for FeedbackNone (first attempt).
func feedbackSection(fb Feedback) string {
	switch fb.Kind {
	case FeedbackNone:
		return ""
	case FeedbackBuildFailed:
		return "Previous attempt failed during IMAGE.BUILD:\n" +
			fb.Message +
			"\n\nFix the build recipe. Do not repeat the same mistake.\n"
	case FeedbackVerifyFailed:
		return "Previous attempt failed during IMAGE.VERIFY:\n" +
			fb.Message +
			"\n\nThe image built but a VERIFY probe failed. Either the probe is wrong, " +
			"or BUILD didn't install what VERIFY checks for. Adjust accordingly.\n"
	case FeedbackSmokeFailed:
		tail := fb.LogTail
		if len(tail) > logTailCap {
			tail = "...[truncated]\n" + tail[len(tail)-logTailCap:]
		}
		wf := fb.Workflow
		if wf == "" {
			wf = "(unknown)"
		}
		return fmt.Sprintf(
			"Previous attempt built and verified, but WORKFLOWS.SCRIPTS.%s failed when run against the cloned repo.\n"+
				"Last script output:\n```\n%s\n```\n\n"+
				"The image is fine; something about how the project bootstraps on top of it is wrong. "+
				"Likely fixes: missing system lib in IMAGE.BUILD, wrong base image major, or a SETUP step that assumes a tool not in the image.\n",
			wf, tail,
		)
	case FeedbackDuplicateFingerprint:
		return "You already submitted a NAOKIFILE with this exact content and it failed with:\n" +
			fb.Message +
			"\n\nProduce a meaningfully different NAOKIFILE. A trivial whitespace or comment change is not enough — change BASE, BUILD, or SETUP to actually fix the problem.\n"
	default:
		return ""
	}
}
