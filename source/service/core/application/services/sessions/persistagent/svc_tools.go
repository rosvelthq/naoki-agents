package persistagent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"naokiagents/service/core/application/library/gitpersist"
	gitpersisttool "naokiagents/service/core/application/library/tools/namespaces/git/persist"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/services/agentruntime/tools/unit"
	"naokiagents/service/core/ports/output"
)

const maxToolResultBytes = 64 * 1024

type runState struct {
	commit      *commitResult
	reject      *rejectResult
	skip        bool
	skipReason  string
	ignoreAdded []string

	// Protected .gitignore patterns (.naoki/): warn once, allow only with explicit confirm.
	protectedIgnoreWarned    bool
	protectedIgnoreConfirmed bool
	protectedIgnoreReason    string
}

type commitResult struct {
	SHA     string
	Branch  string
	Message string
}

type rejectResult struct {
	Reason string
}

func (s *service) tools(env unit.Executor, ws string, state *runState, refreshRemoteURL func(context.Context) (string, error)) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		&gitStatusTool{env: env, ws: ws},
		&gitDiffTool{env: env, ws: ws},
		&readFileTool{env: env, ws: ws},
		&editGitignoreTool{env: env, ws: ws, state: state},
		&commitAndPushTool{env: env, ws: ws, state: state, refreshRemoteURL: refreshRemoteURL},
		&rejectTool{state: state},
	}
}

type gitStatusTool struct {
	env unit.Executor
	ws  string
}

func (t *gitStatusTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "git_status",
		Description: "List modified, added, and untracked files (git status --porcelain).",
		Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
	}
}

func (t *gitStatusTool) ToHumanString(_ output.LLMToolCall) string { return "git_status" }

func (t *gitStatusTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	// -uall lists every untracked file (not just the parent directory) so the
	// agent can inspect nested paths without a separate directory walker.
	res, err := t.env.Exec(ctx, []string{"git", "-C", t.ws, "status", "--porcelain", "-uall"}, t.ws)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if res.ExitCode != 0 {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("git status exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))}, nil
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return agentloopsvc.ToolOutput{Content: "(clean working tree)"}, nil
	}
	return agentloopsvc.ToolOutput{Content: out}, nil
}

type gitDiffTool struct {
	env unit.Executor
	ws  string
}

func (t *gitDiffTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "git_diff",
		Description: "Show unstaged and staged diffs for the workspace.",
		Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
	}
}

func (t *gitDiffTool) ToHumanString(_ output.LLMToolCall) string { return "git_diff" }

func (t *gitDiffTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	res, err := t.env.Exec(ctx, []string{"git", "-C", t.ws, "diff", "HEAD"}, t.ws)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if res.ExitCode != 0 {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("git diff exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))}, nil
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return agentloopsvc.ToolOutput{Content: "(no diff vs HEAD)"}, nil
	}
	return agentloopsvc.ToolOutput{Content: truncateToolContent(out)}, nil
}

type readFileTool struct {
	env unit.Executor
	ws  string
}

func (t *readFileTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "read_file",
		Description: "Read a workspace file to inspect suspicious changes.",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"path":{"type":"string","description":"Relative or absolute path under the workspace"}
			},
			"required":["path"]
		}`),
	}
}

func (t *readFileTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(call.Arguments, &a)
	if a.Path == "" {
		return "read_file"
	}
	return "read_file " + a.Path
}

func (t *readFileTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(callArgs(call), &a); err != nil {
		return agentloopsvc.ToolOutput{Content: "invalid arguments: " + err.Error()}, nil
	}
	abs, err := resolveUnderWorkspace(t.ws, a.Path)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: err.Error()}, nil
	}
	data, err := envReadFile(ctx, t.env, t.ws, abs)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("read failed: %v", err)}, nil
	}
	return agentloopsvc.ToolOutput{Content: truncateToolContent(string(data))}, nil
}

type editGitignoreTool struct {
	env   unit.Executor
	ws    string
	state *runState
}

func (t *editGitignoreTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name: "edit_gitignore",
		Description: "Append patterns to .gitignore so dependency/cache/build noise is not committed. " +
			"Patterns that would ignore .naoki/ (product contract) are refused unless confirm_protected=true with a reason.",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"patterns":{
					"type":"array",
					"items":{"type":"string"},
					"description":"gitignore patterns to append"
				},
				"confirm_protected":{
					"type":"boolean",
					"description":"Required true to append patterns that ignore .naoki/ (extremely rare)"
				},
				"reason":{
					"type":"string",
					"description":"Why ignoring .naoki/ is required when confirm_protected is true"
				}
			},
			"required":["patterns"]
		}`),
	}
}

func (t *editGitignoreTool) ToHumanString(_ output.LLMToolCall) string { return "edit_gitignore" }

func (t *editGitignoreTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Patterns         []string `json:"patterns"`
		ConfirmProtected bool     `json:"confirm_protected"`
		Reason           string   `json:"reason"`
	}
	if err := json.Unmarshal(callArgs(call), &a); err != nil {
		return agentloopsvc.ToolOutput{Content: "invalid arguments: " + err.Error()}, nil
	}
	if len(a.Patterns) == 0 {
		return agentloopsvc.ToolOutput{Content: "patterns is required"}, nil
	}

	var safe, protected []string
	for _, p := range a.Patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if gitpersist.IsProtectedIgnorePattern(p) {
			protected = append(protected, p)
			continue
		}
		safe = append(safe, p)
	}

	if len(protected) > 0 && !a.ConfirmProtected {
		t.state.protectedIgnoreWarned = true
		msg := "WARNING: refused protected gitignore patterns: " + strings.Join(protected, ", ") + "\n" +
			gitpersist.ProtectedIgnoreWarning
		if len(safe) > 0 {
			msg += "\nSafe patterns were not written either — retry without protected patterns, or with confirm_protected=true and reason."
		}
		return agentloopsvc.ToolOutput{Content: msg}, nil
	}
	if len(protected) > 0 {
		reason := strings.TrimSpace(a.Reason)
		if len(reason) < 12 {
			return agentloopsvc.ToolOutput{Content: "confirm_protected requires reason (min 12 chars) explaining why .naoki/ must be ignored"}, nil
		}
		t.state.protectedIgnoreConfirmed = true
		t.state.protectedIgnoreReason = reason
	}

	toWrite := append(append([]string{}, safe...), protected...)
	if len(toWrite) == 0 {
		return agentloopsvc.ToolOutput{Content: "no new patterns added"}, nil
	}

	giPath := path.Join(t.ws, ".gitignore")
	existing, _ := envReadFile(ctx, t.env, t.ws, giPath)
	body := string(existing)
	var added []string
	for _, p := range toWrite {
		if gitignoreHasLine(body, p) {
			continue
		}
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		body += p + "\n"
		added = append(added, p)
	}
	if len(added) == 0 {
		return agentloopsvc.ToolOutput{Content: "no new patterns added"}, nil
	}
	if err := envWriteFile(ctx, t.env, t.ws, giPath, body); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("write .gitignore failed: %v", err)}, nil
	}
	t.state.ignoreAdded = append(t.state.ignoreAdded, added...)
	out := "added to .gitignore: " + strings.Join(added, ", ")
	if t.state.protectedIgnoreConfirmed && len(protected) > 0 {
		out += "\nNOTE: confirmed protected ignore; reason=" + t.state.protectedIgnoreReason
	}
	return agentloopsvc.ToolOutput{Content: out}, nil
}

type commitAndPushTool struct {
	env              unit.Executor
	ws               string
	state            *runState
	refreshRemoteURL func(context.Context) (string, error)
}

func (t *commitAndPushTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name: "commit_and_push",
		Description: "Commit all safe workspace changes as naoki[bot] and push the exec branch. " +
			"Applies deterministic gates (refuses secrets; ignores known junk dirs; refuses new .gitignore lines that hide .naoki/ unless confirmed via edit_gitignore). " +
			"Always stages the full dirty tree that passes gates — do not omit turn work. Reject the whole tree instead of committing a subset.",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"message":{"type":"string","description":"Semantic commit message"}
			},
			"required":["message"]
		}`),
	}
}

func (t *commitAndPushTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(call.Arguments, &a)
	if a.Message == "" {
		return "commit_and_push"
	}
	return "commit_and_push: " + a.Message
}

func (t *commitAndPushTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(callArgs(call), &a); err != nil {
		return agentloopsvc.ToolOutput{Content: "invalid arguments: " + err.Error()}, nil
	}
	msg := strings.TrimSpace(a.Message)
	if msg == "" {
		return agentloopsvc.ToolOutput{Content: "message is required"}, nil
	}

	if blocked, err := t.refuseUnconfirmedProtectedIgnore(ctx); err != nil {
		return agentloopsvc.ToolOutput{Content: "protected-ignore check failed: " + err.Error()}, nil
	} else if blocked != "" {
		return agentloopsvc.ToolOutput{Content: blocked}, nil
	}

	// Always stage the full gated dirty tree. Partial path lists left turn work
	// untracked (commits "succeeded" while agent files never reached the remote).
	payload, err := json.Marshal(map[string]any{
		"message": msg,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{Content: "marshal args: " + err.Error()}, nil
	}
	var (
		content string
		runErr  error
	)
	if t.state.protectedIgnoreConfirmed {
		res, e := gitpersisttool.RunAllowingProtectedIgnoreWithRemoteRefresh(ctx, t.env, payload, t.refreshRemoteURL)
		content, runErr = strings.TrimSpace(res.Content), e
	} else {
		res, e := gitpersisttool.RunWithRemoteRefresh(ctx, t.env, payload, t.refreshRemoteURL)
		content, runErr = strings.TrimSpace(res.Content), e
	}
	if runErr != nil {
		return agentloopsvc.ToolOutput{}, runErr
	}
	// Deterministic gate / soft failures stay in-loop as feedback.
	if strings.Contains(content, "refusing") || strings.Contains(content, "secret-like") ||
		strings.Contains(content, "push failed") || strings.Contains(content, "commit_and_push:") ||
		strings.HasPrefix(content, "git_persist:") {
		return agentloopsvc.ToolOutput{Content: content}, nil
	}
	if strings.Contains(content, "nothing to persist") {
		t.state.skip = true
		t.state.skipReason = "nothing to persist"
		return agentloopsvc.ToolOutput{Content: content, StopReason: agentloopsvc.StopDone}, nil
	}
	if !strings.Contains(content, "persisted") && !strings.Contains(content, "pushed") {
		return agentloopsvc.ToolOutput{Content: content}, nil
	}

	branchRes, err := t.env.Exec(ctx, []string{"git", "-C", t.ws, "rev-parse", "--abbrev-ref", "HEAD"}, t.ws)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("persisted but rev-parse branch failed: %v", err)}, nil
	}
	if branchRes.ExitCode != 0 {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf(
			"persisted but rev-parse branch exit %d: %s", branchRes.ExitCode, strings.TrimSpace(branchRes.Stderr),
		)}, nil
	}
	shaRes, err := t.env.Exec(ctx, []string{"git", "-C", t.ws, "rev-parse", "HEAD"}, t.ws)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("persisted but rev-parse HEAD failed: %v", err)}, nil
	}
	if shaRes.ExitCode != 0 {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf(
			"persisted but rev-parse HEAD exit %d: %s", shaRes.ExitCode, strings.TrimSpace(shaRes.Stderr),
		)}, nil
	}
	branch := strings.TrimSpace(branchRes.Stdout)
	sha := strings.TrimSpace(shaRes.Stdout)
	if branch == "" || sha == "" {
		return agentloopsvc.ToolOutput{Content: "persisted but could not read branch/HEAD"}, nil
	}
	t.state.commit = &commitResult{
		SHA:     sha,
		Branch:  branch,
		Message: msg,
	}
	return agentloopsvc.ToolOutput{
		Content:    content,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

// refuseUnconfirmedProtectedIgnore blocks commits that newly ignore .naoki/
// unless this run confirmed via edit_gitignore.
func (t *commitAndPushTool) refuseUnconfirmedProtectedIgnore(ctx context.Context) (string, error) {
	giPath := path.Join(t.ws, ".gitignore")
	workBytes, err := envReadFile(ctx, t.env, t.ws, giPath)
	if err != nil {
		// No working-tree .gitignore → nothing to poison.
		return "", nil
	}
	headRes, err := t.env.Exec(ctx, []string{"git", "-C", t.ws, "show", "HEAD:.gitignore"}, t.ws)
	head := ""
	if err == nil && headRes.ExitCode == 0 {
		head = headRes.Stdout
	}
	added := gitpersist.ProtectedIgnoreLinesAdded(head, string(workBytes))
	if len(added) == 0 {
		return "", nil
	}
	if t.state.protectedIgnoreConfirmed {
		return "", nil
	}
	return gitpersist.FormatProtectedRefuse(added), nil
}

type rejectTool struct {
	state *runState
}

func (t *rejectTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "reject",
		Description: "Refuse to persist. Use when files look dangerous (secrets, dumps, large binaries).",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"reason":{"type":"string","description":"Why persist is rejected"}
			},
			"required":["reason"]
		}`),
	}
}

func (t *rejectTool) ToHumanString(_ output.LLMToolCall) string { return "reject" }

func (t *rejectTool) Execute(_ context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(callArgs(call), &a)
	reason := strings.TrimSpace(a.Reason)
	if reason == "" {
		reason = "unspecified"
	}
	t.state.reject = &rejectResult{Reason: reason}
	return agentloopsvc.ToolOutput{
		Content:    "REJECTED: " + reason,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func callArgs(call output.LLMToolCall) json.RawMessage {
	if len(call.Arguments) == 0 {
		return json.RawMessage(`{}`)
	}
	return call.Arguments
}

func gitignoreHasLine(content, pattern string) bool {
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == strings.TrimSpace(pattern) {
			return true
		}
	}
	return false
}

func resolveUnderWorkspace(ws, p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", fmt.Errorf("path: empty")
	}
	p = strings.ReplaceAll(p, "\\", "/")
	cleaned := path.Clean(p)
	if !path.IsAbs(cleaned) {
		cleaned = path.Clean(path.Join(ws, cleaned))
	}
	if cleaned != ws && !strings.HasPrefix(cleaned, ws+"/") {
		return "", fmt.Errorf("path: %q outside %s", p, ws)
	}
	return cleaned, nil
}

func truncateToolContent(s string) string {
	const sentinel = "\n... (truncated)"
	if len(s) <= maxToolResultBytes {
		return s
	}
	return s[:maxToolResultBytes-len(sentinel)] + sentinel
}

func envReadFile(ctx context.Context, env unit.Executor, workdir, absPath string) ([]byte, error) {
	res, err := env.Exec(ctx, []string{"cat", absPath}, workdir)
	if err != nil {
		return nil, fmt.Errorf("cat: %w", err)
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("cat exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return []byte(res.Stdout), nil
}

func envWriteFile(ctx context.Context, env unit.Executor, workdir, absPath, content string) error {
	enc := base64.StdEncoding.EncodeToString([]byte(content))
	quoted := strings.ReplaceAll(absPath, "'", "'\\''")
	script := fmt.Sprintf("printf '%%s' '%s' | base64 -d > '%s'", enc, quoted)
	res, err := env.Exec(ctx, []string{"sh", "-c", script}, workdir)
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("write file exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
