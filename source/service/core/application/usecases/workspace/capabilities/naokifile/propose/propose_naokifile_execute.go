package propose

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	lg := u.log(&cmd).With(domainlog.Field("pipeline_phase", "propose_naokifile"))
	if cmd.ProposeAttempt > 0 {
		lg = lg.With(domainlog.Field("propose_attempt", cmd.ProposeAttempt))
	}

	if cmd.RepositoryID == "" {
		return Response{}, errors.New("repository_id is required")
	}

	repo, err := u.repos.GetByID(ctx, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return Response{}, fmt.Errorf("repository %s not found", cmd.RepositoryID)
	}

	provider, err := u.registry.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return Response{}, fmt.Errorf("acquire provider: %w", err)
	}

	t0 := time.Now()
	snap, err := buildSnapshot(ctx, provider, *repo)
	if err != nil {
		lg.Log(domainlog.NewDebug("propose snapshot failed", domainlog.Fields("duration_ms", msSince(t0), "err", err)))
		return Response{}, fmt.Errorf("build snapshot: %w", err)
	}

	var inclBytes int
	for _, f := range snap.files {
		inclBytes += len(f.content)
	}
	lg.Log(domainlog.NewDebug("propose snapshot ok", domainlog.Fields(
		"repository", repo.FullName,
		"branch", repo.DefaultBranch,
		"curated_hits", len(snap.files),
		"top_entries", len(snap.topLevel),
		"included_bytes", inclBytes,
		"duration_ms", msSince(t0),
	)))
	if cmd.Feedback.Kind != "" {
		lg.Log(domainlog.NewDebug("propose prior feedback", domainlog.Fields(
			"feedback_kind", string(cmd.Feedback.Kind),
			"feedback_tail", truncateStr(cmd.Feedback.Message, 200),
			"has_prior_draft", len(cmd.PreviousDraft) > 0,
		)))
	}

	// Empty/placeholder repos: when no language manifest is present, the
	// LLM has nothing to base a SETUP on and tends to hallucinate
	// `npm install` / `go mod download` against files that don't exist,
	// burning the propose-loop budget on guaranteed-ENOENT smokes. Short-
	// circuit with a deterministic placeholder NAOKIFILE so the build
	// pipeline still produces an image and smoke passes trivially.
	// Subsequent pushes that add a manifest will re-trigger evaluation
	// and the LLM will draft a real NAOKIFILE then.
	if isPlaceholderRepo(snap) && cmd.Feedback.Kind == FeedbackNone {
		draft := placeholderDraft(*repo)
		parsed, perr := u.parser.Parse(ctx, draft)
		if perr == nil {
			if verr := naokifile.Validate(parsed.Naokifile); verr == nil {
				canonical, merr := u.parser.Marshal(parsed.Naokifile)
				if merr == nil {
					lg.Log(domainlog.NewInfo("propose placeholder draft (sparse repo)", domainlog.Fields(
						"repository", repo.FullName,
						"top_entries", len(snap.topLevel),
						"canonical_bytes", len(canonical),
					)))
					return Response{
						Draft:   canonical,
						Summary: "Repository has no language manifest; emitted a placeholder NAOKIFILE. Will regenerate once project files land.",
					}, nil
				}
			}
		}
		// On any parser/validator hiccup, fall through to the normal LLM
		// path rather than returning an error — the placeholder is best-
		// effort.
	}

	model := strings.TrimSpace(u.model)
	user := buildUserMessage(snap, cmd.PreviousDraft, cmd.Feedback)
	userBytes := len(user)
	tLLM := time.Now()
	lg.Log(domainlog.NewDebug("propose llm call", domainlog.Fields("model", modelOrDefault(model), "user_msg_bytes", userBytes)))

	out, err := u.llm.Complete(ctx, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: systemPrompt},
		{Role: output.LLMRoleUser, Content: user},
	}, output.LLMCompleteOptions{Model: u.model})
	if err != nil {
		lg.Log(domainlog.NewInfo("propose llm failed", domainlog.Field("duration_ms", msSince(tLLM))))
		return Response{}, fmt.Errorf("llm complete: %w", err)
	}
	lg.Log(domainlog.NewDebug("propose llm ok", domainlog.Fields(
		"completion_chars", len(out.Content),
		"duration_ms", msSince(tLLM),
	)))

	draft, summary, err := extractDraft(out.Content)
	if err != nil {
		lg.Log(domainlog.NewDebug("propose extract draft failed", domainlog.Field("err", err)))
		return Response{}, fmt.Errorf("extract draft: %w", err)
	}
	draft = ensureDefaultTag(draft)
	lg.Log(domainlog.NewDebug("propose draft extracted", domainlog.Field("draft_bytes", len(draft))))

	parsed, err := u.parser.Parse(ctx, draft)
	if err != nil {
		lg.Log(domainlog.NewInfo("propose invalid draft after llm", domainlog.Fields(
			"phase", "parse",
			"err", truncateStr(err.Error(), 300),
		)))
		return Response{Draft: draft, Summary: summary}, fmt.Errorf("%w: parse: %v", ErrInvalidDraft, err)
	}
	_, repoSlug, splitErr := splitFullName(repo.FullName)
	if splitErr != nil {
		return Response{}, splitErr
	}
	parsed.Naokifile = wshelpers.NormalizeDraft(parsed.Naokifile, repoSlug)
	if err := naokifile.Validate(parsed.Naokifile); err != nil {
		lg.Log(domainlog.NewInfo("propose invalid draft after llm", domainlog.Fields(
			"phase", "validate",
			"err", truncateStr(err.Error(), 300),
		)))
		return Response{Draft: draft, Summary: summary}, fmt.Errorf("%w: validate: %v", ErrInvalidDraft, err)
	}
	canonical, err := u.parser.Marshal(parsed.Naokifile)
	if err != nil {
		return Response{}, fmt.Errorf("marshal canonical: %w", err)
	}
	lg.Log(domainlog.NewInfo("propose draft accepted", domainlog.Fields(
		"summary_len", len(summary),
		"canonical_bytes", len(canonical),
		"duration_total_ms", msSince(t0),
	)))
	return Response{Draft: canonical, Summary: summary}, nil
}

func modelOrDefault(m string) string {
	if m == "" {
		return "(default)"
	}
	return m
}

func msSince(start time.Time) int64 {
	if start.IsZero() {
		return 0
	}
	d := time.Since(start)
	if d < 0 {
		return 0
	}
	return d.Milliseconds()
}

func truncateStr(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}

// ErrInvalidDraft is returned when the LLM-produced YAML cannot be
// parsed or fails validation. The agentic worker treats this as a
// retry-with-feedback signal rather than a crash-class infra error;
// Response.Draft on these errors is the (uncanonical) raw draft so the
// next attempt's prompt can echo it back to the model.
var ErrInvalidDraft = errors.New("naokifile draft invalid")

// DefaultTag is injected when the proposer's draft has no top-level TAG
// line. It is a stable, recognizable marker — easy to grep, easy to
// replace once we have a real versioning policy.
const DefaultTag = "autogen-v1"

// topLevelTagRE matches a TAG: line at column zero (top-level YAML key).
// Multiline mode so ^ anchors at any line start; we deliberately do NOT
// match indented TAG keys (those live under a different parent).
var topLevelTagRE = regexp.MustCompile(`(?m)^TAG:`)

// ensureDefaultTag injects `TAG: "autogen-v1"` when the draft has no
// top-level TAG. Step 14 will replace this textual fallback with a full
// parse + canonical re-serialize.
func ensureDefaultTag(draft []byte) []byte {
	if topLevelTagRE.Match(draft) {
		return draft
	}
	prefix := []byte("TAG: \"" + DefaultTag + "\"\n")
	return append(prefix, draft...)
}

func buildSnapshot(ctx context.Context, provider output.VCSProvider, repo vcs.Repository) (snapshot, error) {
	owner, name, err := splitFullName(repo.FullName)
	if err != nil {
		return snapshot{}, err
	}

	top, err := provider.ListTree(ctx, owner, name, repo.DefaultBranch, "", false)
	if err != nil && !errors.Is(err, output.ErrFileNotFound) {
		return snapshot{}, fmt.Errorf("list root: %w", err)
	}
	entries := make([]snapshotEntry, 0, len(top))
	for _, e := range top {
		entries = append(entries, snapshotEntry{path: e.Path, kind: e.Type})
	}

	have := map[string]struct{}{}
	for _, e := range top {
		if e.Type == "blob" {
			have[e.Path] = struct{}{}
		}
	}

	files := make([]snapshotFile, 0, len(curatedFiles))
	used := 0
	for _, path := range curatedFiles {
		if _, ok := have[path]; !ok {
			continue
		}
		body, ferr := provider.GetFileContent(ctx, owner, name, repo.DefaultBranch, path)
		if errors.Is(ferr, output.ErrFileNotFound) {
			continue
		}
		if ferr != nil {
			return snapshot{}, fmt.Errorf("read %s: %w", path, ferr)
		}
		s := string(body)
		remaining := snapshotByteCap - used
		if remaining <= 0 {
			break
		}
		if len(s) > remaining {
			s = s[:remaining] + "\n...[truncated]\n"
		}
		used += len(s)
		files = append(files, snapshotFile{path: path, content: s})
	}

	return snapshot{
		fullName:      repo.FullName,
		defaultBranch: repo.DefaultBranch,
		topLevel:      entries,
		files:         files,
	}, nil
}

func splitFullName(full string) (owner, repo string, err error) {
	i := strings.IndexByte(full, '/')
	if i <= 0 || i == len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full_name %q", full)
	}
	return full[:i], full[i+1:], nil
}

// fenceRE matches a YAML-tagged fenced block. The (?s) flag makes . span
// newlines. We accept ```yaml or ```YAML or ```yml; bare ``` is rejected
// because the model is asked to tag explicitly.
var fenceRE = regexp.MustCompile("(?s)```(?:yaml|YAML|yml)\\s*\\n(.*?)\\n```")

// extractDraft pulls the YAML body and a summary out of an LLM response.
// The summary is everything outside the fence, trimmed; an empty summary
// is allowed (rare but not an error).
func extractDraft(text string) (draft []byte, summary string, err error) {
	m := fenceRE.FindStringSubmatchIndex(text)
	if m == nil {
		return nil, "", errors.New("no fenced YAML block in response")
	}
	body := text[m[2]:m[3]]
	if len(body) == 0 {
		return nil, "", errors.New("empty YAML block in response")
	}
	if len(body) > MaxDraftBytes {
		return nil, "", fmt.Errorf("draft exceeds %d byte cap", MaxDraftBytes)
	}
	pre := strings.TrimSpace(text[:m[0]])
	post := strings.TrimSpace(text[m[1]:])
	summary = strings.TrimSpace(strings.Join(nonEmpty(pre, post), "\n\n"))
	return []byte(body), summary, nil
}

func nonEmpty(parts ...string) []string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// languageManifests is the closed set of files that signal a real
// project — at least one is required for a normal NAOKIFILE to make
// sense. The list intentionally mirrors curatedFiles' manifest entries
// (Dockerfile/compose are infra, not project markers; README is not a
// manifest).
var languageManifests = map[string]struct{}{
	"package.json":     {},
	"pyproject.toml":   {},
	"requirements.txt": {},
	"go.mod":           {},
	"Cargo.toml":       {},
	"build.gradle":     {},
	"build.gradle.kts": {},
	"pom.xml":          {},
	"Gemfile":          {},
	"composer.json":    {},
}

// isPlaceholderRepo returns true when the snapshot has no language
// manifest among its top-level files. Such repos are typically empty
// templates with only README.md committed; routing them through the LLM
// burns budget on hallucinated install commands that all fail ENOENT.
func isPlaceholderRepo(snap snapshot) bool {
	for _, e := range snap.topLevel {
		if e.kind != "blob" {
			continue
		}
		if _, ok := languageManifests[e.path]; ok {
			return false
		}
	}
	return true
}

// placeholderImageName picks a stable IMAGE.NAME for a placeholder
// NAOKIFILE. We use the repository slug (after the "/"), lowercased and
// stripped to [a-z0-9-]; falling back to "placeholder" if nothing is
// usable.
func placeholderImageName(repo vcs.Repository) string {
	full := strings.TrimSpace(repo.FullName)
	slug := full
	if i := strings.LastIndex(full, "/"); i >= 0 && i+1 < len(full) {
		slug = full[i+1:]
	}
	var b strings.Builder
	for _, r := range strings.ToLower(slug) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		case r == '_' || r == '.':
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "placeholder"
	}
	return out
}

// placeholderDraft is the deterministic NAOKIFILE returned for repos
// with no language manifest. Built to pass the parser, the validator,
// and the smoke phase trivially.
func placeholderDraft(repo vcs.Repository) []byte {
	name := placeholderImageName(repo)
	tag := "autogen-placeholder-v1"
	return []byte(fmt.Sprintf(`COMPILER: "1.0"
TAG: "%s"
IMAGE:
  NAME: "%s"
  BASE: "alpine:3.20"
  WORKDIR: "/app"
  BUILD:
    - RUN: "apk add --no-cache ca-certificates"
  VERIFY:
    - RUN: "test -d /app"
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "echo 'Repository has no language manifest yet; NAOKIFILE will be regenerated once code lands.'"
`, tag, name))
}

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
