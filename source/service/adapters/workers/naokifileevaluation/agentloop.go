package naokifileevaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	persistvirtual "naokiagents/service/core/application/usecases/workspace/persist_virtual_draft"
	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// agentLoopDefaultImage is the bootstrap image used when no override is set.
const agentLoopDefaultImage = "docker.io/library/alpine:3.20"

// agentLoopMaxIterFactor multiplies MaxProposeAttempts to cap total LLM turns.
const agentLoopMaxIterFactor = 10

// agentLoopDeps holds optional dependencies for the container-based agent path.
// All fields must be non-nil for the path to activate; see [Handler.WithAgentLoop].
type agentLoopDeps struct {
	runtime  output.ContainerRuntime
	repos    output.VCSRepositoryRepository
	vcs      output.VCSProviderRegistry
	virtuals output.NaokifileRepository
	agent    output.LLMAgent
	model    string
	image    string
}

// WithAgentLoop enables the container-based NAOKIFILE_EVALUATION agent path.
// When all required dependencies are non-nil, Handle replaces the
// propose_naokifile loop with a tool-using agent that explores the cloned
// repository and iteratively edits the NAOKIFILE until `done` builds
// successfully.
func (h *Handler) WithAgentLoop(
	runtime output.ContainerRuntime,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
	virtuals output.NaokifileRepository,
	agent output.LLMAgent,
	model, image string,
) *Handler {
	if runtime == nil || repos == nil || vcs == nil || virtuals == nil || agent == nil {
		return h
	}
	if image == "" {
		image = agentLoopDefaultImage
	}
	h.agentLoop = &agentLoopDeps{
		runtime:  runtime,
		repos:    repos,
		vcs:      vcs,
		virtuals: virtuals,
		agent:    agent,
		model:    model,
		image:    image,
	}
	return h
}

// runAgentLoop executes the container-based NAOKIFILE_EVALUATION flow:
//  1. Bootstrap an alpine container; install git; clone the repo.
//  2. Load the volatile_naokifile (container .naoki/NAOKIFILE → DB virtual → nil).
//  3. Run an LLM agent loop: agent explores files, edits the naokifile, calls done.
//  4. done triggers @Publish (persist + build_image); on failure the error feeds
//     back; on success the job completes.
//
// Returns (note, true, nil) on success, ("", false, nil) when the budget is
// exhausted, ("", false, err) on crash-class failure.
func (h *Handler) runAgentLoop(
	ctx context.Context,
	pipe output.Logger,
	repoID, jobID string,
) (note string, terminal bool, err error) {
	al := h.agentLoop

	repo, err := al.repos.GetByID(ctx, repoID)
	if err != nil {
		return "", false, fmt.Errorf("agentloop: get repo: %w", err)
	}
	if repo == nil {
		return "", false, fmt.Errorf("agentloop: repo %s not found", repoID)
	}

	provider, err := al.vcs.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return "", false, fmt.Errorf("agentloop: resolve provider: %w", err)
	}

	owner, repoName, err := splitRepoFullName(repo.FullName)
	if err != nil {
		return "", false, fmt.Errorf("agentloop: %w", err)
	}

	cloneURL, err := provider.InstallationCloneURL(ctx, owner, repoName)
	if err != nil {
		return "", false, fmt.Errorf("agentloop: mint clone url: %w", err)
	}

	branch := strings.TrimSpace(repo.DefaultBranch)
	if branch == "" {
		branch = "main"
	}

	bootUC := bootstrap.NewUseCase(al.runtime)
	wsOut, err := bootUC.Execute(ctx, bootstrap.Command{
		Image:       al.image,
		ReadOnly:    false,
		Env:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
		NetworkMode: output.NetworkBridge,
		JobID:       jobID,
		Labels: map[string]string{
			"naoki.job_id":   jobID,
			"naoki.repo_key": owner + "/" + repoName,
			"naoki.phase":    "naokifile_evaluation",
		},
		StopTimeout: 5 * time.Second,
	})
	if err != nil {
		return "", false, fmt.Errorf("agentloop: bootstrap: %w", err)
	}
	sess := wsOut.Session
	defer func() { _ = sess.Close() }()

	cID := sess.ContainerID()

	if err := agentEnsureGit(ctx, al.runtime, cID); err != nil {
		return "", false, fmt.Errorf("agentloop: %w", err)
	}

	cloneRes, err := al.runtime.Exec(ctx, cID,
		[]string{"git", "clone", "--depth=1", "--branch", branch, cloneURL, "/workspace"},
		"/")
	if err != nil {
		return "", false, fmt.Errorf("agentloop: clone exec: %w", err)
	}
	if cloneRes.ExitCode != 0 {
		return "", false, fmt.Errorf("agentloop: clone exit %d: %s",
			cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
	}

	// volatile_naokifile: container file → DB virtual → nil.
	volatile := h.loadVolatileNaokifile(ctx, al, cID, repoID)
	pipe.Log(domainlog.NewInfo("agentloop: volatile naokifile loaded",
		domainlog.Fields("has_content", len(volatile) > 0, "content_bytes", len(volatile)),
	))

	maxDoneFailures := h.cfg.MaxProposeAttempts
	maxIter := maxDoneFailures * agentLoopMaxIterFactor

	messages := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: buildAgentSystemPrompt(owner+"/"+repoName, branch, volatile)},
	}

	doneFailures := 0

	for iter := 0; iter < maxIter; iter++ {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		loopLog := pipe.With(domainlog.Field("agent_iter", iter+1))

		resp, llmErr := al.agent.SendMessage(ctx, messages, agentToolSchemas(), output.LLMAgentOptions{
			Model: al.model,
		})
		if llmErr != nil {
			if errors.Is(llmErr, output.ErrLLMTransient) {
				return "", false, fmt.Errorf("agentloop: llm transient: %w", llmErr)
			}
			return "", false, fmt.Errorf("agentloop: llm: %w", llmErr)
		}

		messages = append(messages, output.LLMMessage{
			Role:             output.LLMRoleAssistant,
			Content:          resp.Content,
			ReasoningContent: resp.ReasoningContent,
			ToolCalls:        resp.ToolCalls,
		})

		// Model stopped without tool calls — attempt build as implicit done.
		if resp.FinishReason == output.FinishStop && len(resp.ToolCalls) == 0 {
			loopLog.Log(domainlog.NewInfo("agentloop: implicit stop — attempting build"))
			buildNote, ok, sfail, buildErr := h.tryBuildVolatile(ctx, loopLog, repoID, volatile)
			if ok {
				return buildNote, true, nil
			}
			if errors.Is(buildErr, ErrAwaitingConfiguration) {
				return "", false, buildErr
			}
			doneFailures++
			if doneFailures >= maxDoneFailures {
				break
			}
			messages = append(messages, output.LLMMessage{
				Role:    output.LLMRoleUser,
				Content: agentDoneFailureFeedback(sfail, buildErr),
			})
			continue
		}

		for _, tc := range resp.ToolCalls {
			content, done, ok, buildNote := h.dispatchAgentTool(
				ctx, loopLog, al, cID, repoID, tc, &volatile, &doneFailures,
			)
			messages = append(messages, output.LLMMessage{
				Role:    agentToolResultRole(tc.ID),
				Content: content,
			})
			if done {
				if ok {
					return buildNote, true, nil
				}
				return "", false, nil
			}
		}

		if doneFailures >= maxDoneFailures {
			loopLog.Log(domainlog.NewWarn("agentloop: done failure budget exhausted",
				domainlog.Field("done_failures", doneFailures),
			))
			break
		}
	}

	pipe.Log(domainlog.NewWarn("agentloop: budget exhausted",
		domainlog.Fields("max_iter", maxIter, "done_failures", doneFailures),
	))
	return "", false, nil
}

// dispatchAgentTool routes one tool call and returns:
//   - content: tool result string for the LLM
//   - done: loop should stop (budget or build success)
//   - ok: true when done and build succeeded
//   - buildNote: the success note when ok is true
func (h *Handler) dispatchAgentTool(
	ctx context.Context,
	lg output.Logger,
	al *agentLoopDeps,
	cID, repoID string,
	tc output.LLMToolCall,
	volatile *[]byte,
	doneFailures *int,
) (content string, done bool, ok bool, buildNote string) {
	switch tc.Name {
	case "naokifile_edit":
		return h.toolNaokifileEdit(volatile, tc.Arguments), false, false, ""

	case "naokifile_apply":
		return h.toolNaokifileApply(ctx, volatile, tc.Arguments), false, false, ""

	case "done":
		note, succeeded, sfail, buildErr := h.tryBuildVolatile(ctx, lg, repoID, *volatile)
		if succeeded {
			return "Build succeeded.", true, true, note
		}
		if errors.Is(buildErr, ErrAwaitingConfiguration) {
			return buildErr.Error(), true, false, ""
		}
		*doneFailures++
		fb := agentDoneFailureFeedback(sfail, buildErr)
		lg.Log(domainlog.NewInfo("agentloop: done → build failed",
			domainlog.Fields("done_failures", *doneFailures, "err", agentErrStr(buildErr)),
		))
		if *doneFailures >= h.cfg.MaxProposeAttempts {
			return fb, true, false, ""
		}
		return fb, false, false, ""

	case "read_file":
		return agentExecTool(ctx, al.runtime, cID, agentReadFileArgs(tc.Arguments)), false, false, ""

	case "list_dir":
		return agentExecTool(ctx, al.runtime, cID, agentListDirArgs(tc.Arguments)), false, false, ""

	case "run_command":
		return agentExecTool(ctx, al.runtime, cID, agentRunCmdArgs(tc.Arguments)), false, false, ""

	default:
		return fmt.Sprintf("unknown tool: %s", tc.Name), false, false, ""
	}
}

// tryBuildVolatile persists the volatile NAOKIFILE to the DB virtual store
// (so resolve_for_repo picks it up), then delegates to the standard build+smoke
// pipeline. It is the implementation target of the agent's `done` tool.
func (h *Handler) tryBuildVolatile(
	ctx context.Context,
	pipe output.Logger,
	repoID string,
	volatile []byte,
) (note string, terminal bool, sfail *SmokeFailure, err error) {
	if len(volatile) == 0 {
		return "", false, nil, fmt.Errorf("naokifile is empty — write content before calling done")
	}

	// Parse to validate; canonical form is required by persistVirtual.
	parsed, parseErr := h.parser.Parse(ctx, volatile)
	if parseErr != nil {
		return "", false, nil, fmt.Errorf("parse error: %w", parseErr)
	}
	canonical, marshalErr := h.parser.Marshal(parsed.Naokifile)
	if marshalErr != nil {
		return "", false, nil, fmt.Errorf("marshal error: %w", marshalErr)
	}

	if _, perr := h.persistVirtual.Execute(ctx, persistvirtual.Command{
		RepoID:        repoID,
		CanonicalYAML: canonical,
	}); perr != nil {
		return "", false, nil, fmt.Errorf("persist volatile: %w: %w", perr, output.ErrInfrastructure)
	}

	return h.tryEvaluateWithSmoke(ctx, pipe, repoID)
}

// loadVolatileNaokifile implements the loading chain:
// container .naoki/NAOKIFILE → DB virtual → nil.
func (h *Handler) loadVolatileNaokifile(
	ctx context.Context,
	al *agentLoopDeps,
	cID, repoID string,
) []byte {
	res, err := al.runtime.Exec(ctx, cID,
		[]string{"cat", "/workspace/.naoki/NAOKIFILE"},
		"/workspace")
	if err == nil && res.ExitCode == 0 && strings.TrimSpace(res.Stdout) != "" {
		return []byte(res.Stdout)
	}

	v, err := al.virtuals.GetByRepoID(ctx, repoID)
	if err == nil && len(v.Content) > 0 {
		return v.Content
	}

	return nil
}

// toolNaokifileEdit performs a str_replace on the volatile NAOKIFILE content.
func (h *Handler) toolNaokifileEdit(volatile *[]byte, raw json.RawMessage) string {
	var a struct {
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return fmt.Sprintf("invalid arguments: %v", err)
	}
	if a.OldString == "" {
		return "old_string must not be empty"
	}
	current := string(*volatile)
	count := strings.Count(current, a.OldString)
	if count == 0 {
		return "old_string not found in current naokifile"
	}
	if count > 1 {
		return fmt.Sprintf("old_string matches %d times — make it more specific", count)
	}
	*volatile = []byte(strings.Replace(current, a.OldString, a.NewString, 1))
	return fmt.Sprintf("ok — replaced 1 occurrence (%d bytes)", len(*volatile))
}

// agentExecTool runs args in the container and returns combined output.
func agentExecTool(ctx context.Context, rt output.ContainerRuntime, cID string, args []string) string {
	if len(args) == 0 {
		return "invalid or missing arguments"
	}
	res, err := rt.Exec(ctx, cID, args, "/workspace")
	if err != nil {
		return fmt.Sprintf("exec error: %v", err)
	}
	out := res.Stdout
	if res.ExitCode != 0 {
		if res.Stderr != "" {
			out += "\nstderr: " + res.Stderr
		}
		out = fmt.Sprintf("exit %d\n%s", res.ExitCode, out)
	}
	if len(out) > 32*1024 {
		out = out[:32*1024] + "\n... (truncated)"
	}
	return out
}

func agentReadFileArgs(raw json.RawMessage) []string {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || a.Path == "" {
		return []string{"/bin/sh", "-c", "echo 'missing path argument'"}
	}
	p := a.Path
	if !strings.HasPrefix(p, "/") {
		p = "/workspace/" + strings.TrimPrefix(p, "./")
	}
	return []string{"cat", "--", p}
}

func agentListDirArgs(raw json.RawMessage) []string {
	var a struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		a.Path = "/workspace"
	}
	p := a.Path
	if p == "" || p == "." {
		p = "/workspace"
	} else if !strings.HasPrefix(p, "/") {
		p = "/workspace/" + strings.TrimPrefix(p, "./")
	}
	maxDepth := "2"
	if a.Recursive {
		maxDepth = "5"
	}
	return []string{
		"find", p,
		"-not", "-path", "*/.git/*",
		"-maxdepth", maxDepth,
		"-printf", "%y\t%p\n",
	}
}

func agentRunCmdArgs(raw json.RawMessage) []string {
	var a struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || strings.TrimSpace(a.Command) == "" {
		return []string{"/bin/sh", "-c", "echo 'missing command argument'"}
	}
	return []string{"/bin/sh", "-c", a.Command}
}

// agentToolResultRole encodes a tool-result message role using the same
// "tool:<callID>" sentinel the LLMAgent adapter recognises.
func agentToolResultRole(callID string) output.LLMMessageRole {
	return output.LLMMessageRole("tool:" + callID)
}

func agentDoneFailureFeedback(sfail *SmokeFailure, buildErr error) string {
	if sfail != nil {
		tail := sfail.LogTail
		if len(tail) > 800 {
			tail = tail[len(tail)-800:]
		}
		return fmt.Sprintf(
			"Build passed but smoke failed in workflow %q:\n%s\n\nFix the NAOKIFILE and call done again.",
			sfail.Workflow, tail,
		)
	}
	errMsg := agentErrStr(buildErr)
	if len(errMsg) > 1200 {
		errMsg = errMsg[len(errMsg)-1200:]
	}
	return fmt.Sprintf("Build failed:\n%s\n\nFix the NAOKIFILE and call done again.", errMsg)
}

func buildAgentSystemPrompt(repoKey, branch string, volatile []byte) string {
	var b strings.Builder
	b.WriteString(`You are Naoki, an expert infrastructure engineer. Write a NAOKIFILE that builds a Docker image for this repository.

THE GOLDEN RULE
If it belongs to the reusable environment, put it in IMAGE.BUILD.
If it depends on the cloned repository, put it in WORKFLOWS.SCRIPTS.

CRITICAL: IMAGE.BUILD and IMAGE.VERIFY run WITHOUT the repository cloned. You CANNOT run npm install, pip install, or any project-specific command in BUILD — those go in WORKFLOWS.SCRIPTS.SETUP.

IMAGE.BUILD — installs OS packages, language runtimes, package managers, global CLIs, git, certificates, shell utilities. These are reusable across repositories.

IMAGE.VERIFY — fast sanity checks inside the built image before publish. Runs WITHOUT the repo. Check that installed tools work (node --version, python --version). Blocking: if verify fails the image is not published.

WORKFLOWS.SCRIPTS.SETUP — runs AFTER the repo is cloned into IMAGE.WORKDIR. Project-level installs: npm install, pip install -r requirements.txt, bundle install, go mod download. Depends on repo files.

EXPLORATION RULES
- ALWAYS explore the repository first with list_dir and read_file. Do NOT guess from the repo name.
- Only write steps based on evidence you find in the actual files.
- If a repo only has a README, the NAOKIFILE is minimal: pick a small base image, write one echo build step, and call done.
- Never invent file paths, JAR names, build artifacts, or dependency versions you did not see.

Use naokifile_apply to write the NAOKIFILE as JSON:

{
  "compiler": "1.0",
  "tag": "latest",
  "image": {
    "name": "<image-name>",
    "base": "<base-image>",
    "workdir": "<path>",
    "build": {"steps": [{"run": "<command>"}]},
    "verify": {"steps": [{"run": "<command>"}]}
  },
  "workflows": {
    "scripts": {
      "SETUP": {"steps": [{"run": "<command>"}]}
    }
  }
}

Repository: `)
	b.WriteString(repoKey)
	b.WriteString("\nBranch: ")
	b.WriteString(branch)
	b.WriteString("\nCloned to: /workspace\n")

	if len(volatile) > 0 {
		b.WriteString("\nExisting NAOKIFILE content:\n```yaml\n")
		b.Write(volatile)
		b.WriteString("\n```\n")
	} else {
		b.WriteString("\nNo NAOKIFILE exists yet — you will create one from scratch.\n")
	}
	return b.String()
}

func agentToolSchemas() []output.ToolSchema {
	return []output.ToolSchema{
		{
			Name:        "list_dir",
			Description: "List files and directories. Defaults to /workspace; recursive capped at depth 5.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path":      {"type": "string"},
					"recursive": {"type": "boolean", "default": false}
				},
				"additionalProperties": false
			}`),
		},
		{
			Name:        "read_file",
			Description: "Read a file from the cloned repository. Returns up to 32 KiB.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {"type": "string"}
				},
				"required": ["path"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "run_command",
			Description: "Run a read-only shell command inside the repository (cat, head, grep, etc.).",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"command": {"type": "string"}
				},
				"required": ["command"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "naokifile_edit",
			Description: "Replace one exact occurrence of old_string with new_string in the current NAOKIFILE.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"old_string": {"type": "string"},
					"new_string": {"type": "string"}
				},
				"required": ["old_string", "new_string"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "naokifile_apply",
			Description: "Apply a complete NAOKIFILE from structured JSON. Accepts the full NAOKIFILE schema as JSON — this is the only way to write the NAOKIFILE and guarantees valid YAML output.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"compiler": {"type": "string", "description": "Compiler version pin, e.g. \"1.0\""},
					"tag":      {"type": "string"},
					"image": {
						"type": "object",
						"required": ["name", "base"],
						"properties": {
							"name":    {"type": "string"},
							"base":    {"type": "string"},
							"workdir": {"type": "string"},
							"build": {
								"type": "object",
								"properties": {
									"steps": {
										"type": "array",
										"items": {
											"type": "object",
											"required": ["run"],
											"properties": {"run": {"type": "string"}}
										}
									}
								}
							},
							"verify": {
								"type": "object",
								"properties": {
									"steps": {
										"type": "array",
										"items": {
											"type": "object",
											"required": ["run"],
											"properties": {"run": {"type": "string"}}
										}
									}
								}
							}
						}
					},
					"workflows": {
						"type": "object",
						"properties": {
							"scripts": {
								"type": "object",
								"properties": {
									"SETUP": {
										"type": "object",
										"properties": {
											"steps": {
												"type": "array",
												"items": {
													"type": "object",
													"required": ["run"],
													"properties": {"run": {"type": "string"}}
												}
											}
										}
									}
								}
							}
						}
					}
				},
				"required": ["compiler", "tag", "image"],
				"additionalProperties": false
			}`),
		},
		{
			Name:        "done",
			Description: "Build the Docker image from the current in-memory NAOKIFILE. Returns success or build errors.",
			Schema: json.RawMessage(`{
				"type": "object",
				"properties": {},
				"additionalProperties": false
			}`),
		},
	}
}

// toolNaokifileApply accepts the NAOKIFILE as structured JSON, validates it
// via the parser, and stores the canonical YAML as the volatile draft.
// This is the preferred way to write the NAOKIFILE — the LLM produces JSON,
// and the tool guarantees valid YAML output.
func (h *Handler) toolNaokifileApply(ctx context.Context, volatile *[]byte, raw json.RawMessage) string {
	var nf naokifile.Naokifile
	if err := json.Unmarshal(raw, &nf); err != nil {
		return fmt.Sprintf("invalid JSON: %v", err)
	}

	canonical, err := h.parser.Marshal(nf)
	if err != nil {
		return fmt.Sprintf("marshal error: %v", err)
	}

	// Round-trip through Parse to catch semantic errors.
	if _, err := h.parser.Parse(ctx, canonical); err != nil {
		return fmt.Sprintf("validation error: %v", err)
	}

	*volatile = canonical
	return fmt.Sprintf("ok — naokifile applied (%d bytes)", len(canonical))
}

func splitRepoFullName(full string) (owner, name string, err error) {
	i := strings.IndexByte(full, '/')
	if i <= 0 || i == len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full_name %q", full)
	}
	return full[:i], full[i+1:], nil
}

func agentErrStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// agentEnsureGit checks for git inside the container and installs it if
// missing, covering the major Linux package managers (apk, apt-get, dnf,
// yum, zypper, pacman). Mirrors the NAOKIFILE_EVALUATION "Install Git" step.
func agentEnsureGit(ctx context.Context, rt output.ContainerRuntime, cID string) error {
	const script = `set -e
if command -v git >/dev/null 2>&1; then exit 0; fi
if command -v apk >/dev/null 2>&1; then apk add --no-cache git
elif command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*
elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git
elif command -v yum >/dev/null 2>&1; then yum install -y -q git
elif command -v zypper >/dev/null 2>&1; then zypper -n install git
elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git
else echo "naoki: no supported package manager" >&2; exit 1
fi`
	res, err := rt.Exec(ctx, cID, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return fmt.Errorf("ensure git: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("ensure git exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
