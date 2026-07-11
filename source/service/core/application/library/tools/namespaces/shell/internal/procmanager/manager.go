// Package procmanager tracks long-lived commands inside an Environment.
//
// Processes run in a new session (setsid) so they outlive Docker exec sessions.
// Metadata and logs live under /tmp/naoki-proc/<id>/ — the workspace equivalent
// of Cursor background terminals/tasks, not a Magiver rewrite of shell_run.
package procmanager

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

const (
	RootDir = "/tmp/naoki-proc"

	StatusRunning = "running"
	StatusExited  = "exited"
	StatusUnknown = "unknown"
)

// Process is one tracked background command.
type Process struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd"`
	PID       int    `json:"pid"`
	Status    string `json:"status"`
	StartedAt string `json:"started_at,omitempty"`
	ExitHint  string `json:"exit_hint,omitempty"`
}

// Listener is a TCP socket currently listening in the environment.
type Listener struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	PID      int    `json:"pid,omitempty"`
	Process  string `json:"process,omitempty"`
}

// StartOpts configures a background process.
type StartOpts struct {
	Command string
	Cwd     string
	Name    string
	Settle  time.Duration
}

// StartResult is returned after launching a background process.
type StartResult struct {
	OK         bool       `json:"ok"`
	Process    Process    `json:"process"`
	Listeners  []Listener `json:"listeners,omitempty"`
	StdoutTail string     `json:"stdout_tail,omitempty"`
	StderrTail string     `json:"stderr_tail,omitempty"`
	Error      string     `json:"error,omitempty"`
	Hint       string     `json:"hint,omitempty"`
}

// ListResult is the inventory of tracked processes plus live listeners.
type ListResult struct {
	OK        bool       `json:"ok"`
	Processes []Process  `json:"processes"`
	Listeners []Listener `json:"listeners"`
	Hint      string     `json:"hint,omitempty"`
}

// LogsResult is a log slice for one process.
type LogsResult struct {
	OK     bool   `json:"ok"`
	ID     string `json:"id"`
	Status string `json:"status"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Error  string `json:"error,omitempty"`
}

// StopResult reports whether a process was signaled.
type StopResult struct {
	OK     bool   `json:"ok"`
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type metaFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
	PID     int    `json:"pid"`
	Started string `json:"started_at"`
}

// Start launches command in a detached session inside env and registers it.
func Start(ctx context.Context, env output.Environment, opts StartOpts) (StartResult, error) {
	cmd := strings.TrimSpace(opts.Command)
	if cmd == "" {
		return StartResult{OK: false, Error: "command is required"}, nil
	}
	cwd := strings.TrimSpace(opts.Cwd)
	if cwd == "" {
		cwd = "/workspace"
	}
	settle := opts.Settle
	if settle <= 0 {
		settle = 800 * time.Millisecond
	}
	id, err := newID()
	if err != nil {
		return StartResult{}, err
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = shortCommand(cmd)
	}
	dir := RootDir + "/" + id
	started := time.Now().UTC().Format(time.RFC3339)

	// 1) Prepare directory + meta skeleton.
	prep := fmt.Sprintf(`mkdir -p %s && printf '%%s' %s > %s/meta.json && printf '%%s' %s > %s/started_at`,
		shQuote(dir), shQuote(string(mustJSON(metaFile{
			ID: id, Name: name, Command: cmd, Cwd: cwd, Started: started,
		}))), shQuote(dir), shQuote(started), shQuote(dir))
	if _, err := env.Exec(ctx, []string{"sh", "-c", prep}, cwd); err != nil {
		return StartResult{}, fmt.Errorf("shell_process_start prepare: %w", err)
	}

	// 2) Launch in a new session so Docker exec teardown does not SIGHUP the child.
	// Child writes its own pid (session leader) so we do not depend on $! / setsid parent.
	launch := fmt.Sprintf(
		`cd %s && setsid sh -c %s >%s/stdout.log 2>%s/stderr.log </dev/null &
for i in 1 2 3 4 5 6 7 8 9 10; do
  if [ -s %s/pid ]; then break; fi
  sleep 0.1
done
cat %s/pid 2>/dev/null`,
		shQuote(cwd),
		shQuote(fmt.Sprintf("echo $$ > %s/pid; exec %s", dir, cmd)),
		shQuote(dir),
		shQuote(dir),
		shQuote(dir),
		shQuote(dir),
	)
	launchRes, err := env.Exec(ctx, []string{"sh", "-c", launch}, cwd)
	if err != nil {
		return StartResult{}, fmt.Errorf("shell_process_start launch: %w", err)
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(launchRes.Stdout))
	if perr != nil || pid <= 0 {
		return StartResult{
			OK:         false,
			Error:      fmt.Sprintf("failed to capture pid: %q", strings.TrimSpace(launchRes.Stdout)),
			StderrTail: trimTail(launchRes.Stderr, 2000),
		}, nil
	}

	// Persist full meta including pid.
	meta := metaFile{ID: id, Name: name, Command: cmd, Cwd: cwd, PID: pid, Started: started}
	writeMeta := fmt.Sprintf(`printf '%%s' %s > %s/meta.json`,
		shQuote(string(mustJSON(meta))), shQuote(dir+"/meta.json"))
	if _, err := env.Exec(ctx, []string{"sh", "-c", writeMeta}, cwd); err != nil {
		return StartResult{}, fmt.Errorf("shell_process_start meta: %w", err)
	}

	// 3) Settle, then classify.
	select {
	case <-ctx.Done():
		return StartResult{}, ctx.Err()
	case <-time.After(settle):
	}

	alive := pidAlive(ctx, env, pid)
	stdoutTail := readTail(ctx, env, dir+"/stdout.log", 2000)
	stderrTail := readTail(ctx, env, dir+"/stderr.log", 2000)
	status := StatusRunning
	exitHint := ""
	if !alive || looksFailed(stdoutTail, stderrTail) {
		status = StatusExited
		exitHint = firstNonEmpty(stderrTail, stdoutTail)
		_ = signalGroup(ctx, env, pid, true)
	}

	listeners, _ := listListeners(ctx, env)
	out := StartResult{
		OK:         status == StatusRunning,
		Process:    Process{ID: id, Name: name, Command: cmd, Cwd: cwd, PID: pid, Status: status, StartedAt: started, ExitHint: trimTail(exitHint, 800)},
		Listeners:  listeners,
		StdoutTail: stdoutTail,
		StderrTail: stderrTail,
	}
	if out.OK {
		out.Hint = "Background process registered. Use shell_process_logs / shell_process_list / shell_process_stop. Do not start the same server again with shell_run."
	} else {
		out.Error = "process exited during settle (or bind failed)"
		out.Hint = "If stderr shows EADDRINUSE, call shell_process_list — a server may already be listening; reuse it and the environment preview instead of killing/restarting blindly."
	}
	return out, nil
}

// List returns tracked processes (refreshed) and current listeners.
func List(ctx context.Context, env output.Environment) (ListResult, error) {
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(`ls -1 %s 2>/dev/null || true`, shQuote(RootDir))}, "/workspace")
	if err != nil {
		return ListResult{}, fmt.Errorf("shell_process_list: %w", err)
	}
	var procs []Process
	for _, id := range strings.Fields(res.Stdout) {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		p, ok := loadProcess(ctx, env, id)
		if !ok {
			continue
		}
		procs = append(procs, p)
	}
	listeners, _ := listListeners(ctx, env)
	return ListResult{
		OK:        true,
		Processes: procs,
		Listeners: listeners,
		Hint:      "Before starting a dev server, check listeners for the target port. Use shell_process_start for long-lived processes — never shell_run.",
	}, nil
}

// Logs returns the last n lines of stdout/stderr for id.
func Logs(ctx context.Context, env output.Environment, id string, lines int) (LogsResult, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return LogsResult{OK: false, Error: "id is required"}, nil
	}
	if lines <= 0 {
		lines = 80
	}
	if lines > 500 {
		lines = 500
	}
	p, ok := loadProcess(ctx, env, id)
	if !ok {
		return LogsResult{OK: false, ID: id, Error: "unknown process id"}, nil
	}
	dir := RootDir + "/" + id
	out := readTailLines(ctx, env, dir+"/stdout.log", lines)
	errOut := readTailLines(ctx, env, dir+"/stderr.log", lines)
	return LogsResult{OK: true, ID: id, Status: p.Status, Stdout: out, Stderr: errOut}, nil
}

// Stop signals the process group (TERM then KILL).
func Stop(ctx context.Context, env output.Environment, id string) (StopResult, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return StopResult{OK: false, Error: "id is required"}, nil
	}
	p, ok := loadProcess(ctx, env, id)
	if !ok {
		return StopResult{OK: false, ID: id, Error: "unknown process id"}, nil
	}
	if p.Status != StatusRunning {
		return StopResult{OK: true, ID: id, Status: p.Status}, nil
	}
	_ = signalGroup(ctx, env, p.PID, true)
	time.Sleep(200 * time.Millisecond)
	alive := pidAlive(ctx, env, p.PID)
	status := StatusExited
	if alive {
		status = StatusRunning
		return StopResult{OK: false, ID: id, Status: status, Error: "process still alive after kill"}, nil
	}
	return StopResult{OK: true, ID: id, Status: status}, nil
}

func loadProcess(ctx context.Context, env output.Environment, id string) (Process, bool) {
	dir := RootDir + "/" + id
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(`cat %s 2>/dev/null`, shQuote(dir+"/meta.json"))}, "/workspace")
	if err != nil || strings.TrimSpace(res.Stdout) == "" {
		return Process{}, false
	}
	var m metaFile
	if json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &m) != nil {
		return Process{}, false
	}
	status := StatusUnknown
	if m.PID > 0 {
		if pidAlive(ctx, env, m.PID) {
			status = StatusRunning
		} else {
			status = StatusExited
		}
	}
	return Process{
		ID:        m.ID,
		Name:      m.Name,
		Command:   m.Command,
		Cwd:       m.Cwd,
		PID:       m.PID,
		Status:    status,
		StartedAt: m.Started,
	}, true
}

func pidAlive(ctx context.Context, env output.Environment, pid int) bool {
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(`kill -0 %d 2>/dev/null && echo alive || echo dead`, pid)}, "/workspace")
	if err != nil {
		return false
	}
	return strings.Contains(res.Stdout, "alive")
}

func signalGroup(ctx context.Context, env output.Environment, pid int, kill bool) error {
	script := fmt.Sprintf(`kill -TERM -%d 2>/dev/null; sleep 0.3; kill -0 %d 2>/dev/null && kill -KILL -%d 2>/dev/null; true`, pid, pid, pid)
	if !kill {
		script = fmt.Sprintf(`kill -TERM -%d 2>/dev/null; true`, pid)
	}
	_, err := env.Exec(ctx, []string{"sh", "-c", script}, "/workspace")
	return err
}

func listListeners(ctx context.Context, env output.Environment) ([]Listener, error) {
	// BusyBox-friendly: ss preferred, netstat fallback. Emit TSV then parse in Go.
	script := `
if command -v ss >/dev/null 2>&1; then
  ss -lntp 2>/dev/null | awk 'NR>1 && /LISTEN/ {
    split($4,a,":"); port=a[length(a)];
    pid=""; name="";
    if (match($0, /pid=[0-9]+/)) { s=substr($0,RSTART+4,RLENGTH-4); pid=s }
    if (match($0, /users:\(\(\"[^\"]+/)) { s=substr($0,RSTART,RLENGTH); sub(/users:\(\(\"/,"",s); name=s }
    printf "tcp\t%s\t%s\t%s\n", port, pid, name
  }'
elif command -v netstat >/dev/null 2>&1; then
  netstat -lntp 2>/dev/null | awk 'NR>2 && /LISTEN/ {
    split($4,a,":"); port=a[length(a)];
    split($7,b,"/"); pid=b[1]; name=b[2];
    printf "tcp\t%s\t%s\t%s\n", port, pid, name
  }'
fi
`
	res, err := env.Exec(ctx, []string{"sh", "-c", script}, "/workspace")
	if err != nil {
		return nil, err
	}
	var out []Listener
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		port, _ := strconv.Atoi(parts[1])
		if port <= 0 {
			continue
		}
		l := Listener{Protocol: parts[0], Address: "0.0.0.0", Port: port}
		if len(parts) > 2 {
			l.PID, _ = strconv.Atoi(parts[2])
		}
		if len(parts) > 3 {
			l.Process = parts[3]
		}
		out = append(out, l)
	}
	return out, nil
}

func readTail(ctx context.Context, env output.Environment, path string, bytes int) string {
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(`tail -c %d %s 2>/dev/null || true`, bytes, shQuote(path))}, "/workspace")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(res.Stdout)
}

func readTailLines(ctx context.Context, env output.Environment, path string, lines int) string {
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(`tail -n %d %s 2>/dev/null || true`, lines, shQuote(path))}, "/workspace")
	if err != nil {
		return ""
	}
	return res.Stdout
}

func looksFailed(stdout, stderr string) bool {
	combined := strings.ToLower(stdout + "\n" + stderr)
	for _, m := range []string{
		"eaddrinuse",
		"address already in use",
		"failed to start server",
		"error: listen",
		"bind: address already in use",
		"port is already allocated",
	} {
		if strings.Contains(combined, m) {
			return true
		}
	}
	return false
}

func newID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func shortCommand(cmd string) string {
	fields := strings.Fields(cmd)
	switch len(fields) {
	case 0:
		return "proc"
	case 1:
		return fields[0]
	default:
		return fields[0] + " " + fields[1]
	}
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func trimTail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
