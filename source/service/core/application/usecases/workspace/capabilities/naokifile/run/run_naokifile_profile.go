package run

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/repoprofile"
	agentlooptools "naokiagents/service/core/application/library/tools"
	fsfindfiles "naokiagents/service/core/application/library/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/memorytools"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// The profile run's budget: a short read-only pass on the NAOKIFILE model.
const (
	ProfileMaxIterations = 20
	// profileSaveNudgeAt is how many reading calls may remain before every
	// tool result reminds the model to save: a model that keeps exploring
	// until the budget runs out otherwise leaves nothing behind.
	profileSaveNudgeAt = 6
	ProfileWallClock   = 4 * time.Minute
	// profileDeadline also covers provisioning and cloning around the loop.
	profileDeadline = ProfileWallClock + 3*time.Minute
	// profileSaveTimeout bounds persisting what the loop buffered, even when
	// the deadline has passed.
	profileSaveTimeout = 30 * time.Second
	// ProfilePhase labels the sandbox for the reaper. It carries no job id on
	// purpose: the job finishes while the profile still runs.
	ProfilePhase = "repository_profile"
)

// Why a profile run did nothing.
const (
	ProfileSkippedOff     = "memory is off"
	ProfileSkippedCurrent = "profile is current"
	ProfileSkippedHead    = "profile matches HEAD"
)

// ProfileCommand asks for the repository profile after a successful NAOKIFILE
// evaluation.
type ProfileCommand struct {
	JobID          string
	OrganizationID string
	RepoID         string
	// Trigger names the evaluation path that succeeded, for the log.
	Trigger string
	Log     output.Logger
}

// ProfileResult is what one profile run did.
type ProfileResult struct {
	// Skipped says why nothing ran; "" when the loop ran.
	Skipped string
	// Written counts the notes stored, the map included.
	Written    int
	Iterations int
	StopReason string
	Duration   time.Duration
}

// StartProfile runs Profile in the background and returns at once. It never
// fails or delays its caller: the outcome is only logged.
func (u *UseCase) StartProfile(ctx context.Context, cmd ProfileCommand) {
	if u.memory == nil || strings.TrimSpace(cmd.OrganizationID) == "" || cmd.RepoID == "" || cmd.JobID == "" {
		return
	}
	log := profileLog(cmd.Log)
	ctx = context.WithoutCancel(ctx)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Log(domainlog.NewError("naokifile_profile: panic", domainlog.Fields("repository_id", cmd.RepoID, "panic", fmt.Sprint(r))))
			}
		}()
		res, err := u.Profile(ctx, cmd)
		logProfile(log, cmd, res, err)
	}()
}

// Profile writes the repository profile when it is missing or stale: a short
// read-only loop over a fresh clone, then one note per section the loop saved.
func (u *UseCase) Profile(ctx context.Context, cmd ProfileCommand) (ProfileResult, error) {
	start := time.Now()
	if u.memory == nil || strings.TrimSpace(cmd.OrganizationID) == "" {
		return ProfileResult{Skipped: ProfileSkippedOff}, nil
	}
	if cmd.RepoID == "" || cmd.JobID == "" {
		return ProfileResult{}, errors.New("naokifile_profile: repository and job are required")
	}
	log := profileLog(cmd.Log)
	scope := interfaces.NaokifileMemoryScope{OrganizationID: cmd.OrganizationID, RepositoryID: cmd.RepoID}
	ctx, cancel := context.WithTimeout(ctx, profileDeadline)
	defer cancel()

	// Age alone first, so a current profile costs no sandbox.
	if want, err := u.memory.WantProfile(ctx, scope, ""); err != nil {
		return ProfileResult{}, fmt.Errorf("naokifile_profile: decide: %w", err)
	} else if !want {
		return ProfileResult{Skipped: ProfileSkippedCurrent, Duration: time.Since(start)}, nil
	}

	cl, err := u.openClone(ctx, cmd.RepoID, cmd.JobID+"-profile", map[string]string{
		"naoki.phase":          ProfilePhase,
		"naoki.profile_of_job": cmd.JobID,
	})
	if err != nil {
		return ProfileResult{Duration: time.Since(start)}, fmt.Errorf("naokifile_profile: %w", err)
	}
	defer cl.destroy()

	var head string
	if res, err := cl.env.Exec(ctx, []string{"git", "-C", "/workspace", "rev-parse", "HEAD"}, "/"); err == nil && res.ExitCode == 0 {
		head = strings.TrimSpace(res.Stdout)
	}
	if head != "" {
		want, err := u.memory.WantProfile(ctx, scope, head)
		if err != nil {
			return ProfileResult{Duration: time.Since(start)}, fmt.Errorf("naokifile_profile: decide at head: %w", err)
		}
		if !want {
			return ProfileResult{Skipped: ProfileSkippedHead, Duration: time.Since(start)}, nil
		}
	}
	tags := detectTags(ctx, cl.env, log)

	buf := &memorytools.RepoProfileBuffer{}
	iterations, stop, loopErr := u.runReadOnlyLoop(ctx, cmd.JobID,
		agenthelpers.BuildProfilePrompt(cl.owner+"/"+cl.name, cl.branch, u.cfg.WorkspaceName, ProfileMaxIterations),
		withSaveNudge(buf, ProfileMaxIterations,
			fslistdir.New(cl.host),
			fsfindfiles.New(cl.host),
			fsgrep.New(cl.host),
			fsreadfile.New(cl.host),
		)(memorytools.NewSetRepoProfile(buf)))
	out := ProfileResult{Iterations: iterations, StopReason: stop}
	if loopErr != nil {
		loopErr = fmt.Errorf("naokifile_profile: loop: %w", loopErr)
	}

	// What the loop saved is kept however it stopped: a run out of rounds
	// still leaves the sections it finished.
	written, saveErr := u.saveProfile(ctx, scope, cmd.JobID, head, tags, buf)
	out.Written = written
	out.Duration = time.Since(start)
	return out, errors.Join(loopErr, saveErr)
}

func (u *UseCase) saveProfile(ctx context.Context, scope interfaces.NaokifileMemoryScope, jobID, head string, tags []string, buf *memorytools.RepoProfileBuffer) (int, error) {
	if buf.Empty() {
		return 0, nil
	}
	req := interfaces.NaokifileRepositoryProfileRequest{Scope: scope, JobID: jobID, Overview: buf.Overview, Anchor: head, Tags: tags}
	for _, s := range repoprofile.Sections {
		if body, ok := buf.Sections[s.Title]; ok {
			req.Sections = append(req.Sections, interfaces.NaokifileProfileSection{Title: s.Title, Body: body})
		}
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), profileSaveTimeout)
	defer cancel()
	res, err := u.memory.RecordRepositoryProfile(sctx, req)
	written := 0
	if res.Map.Written {
		written++
	}
	for _, s := range res.Sections {
		if s.Result.Written {
			written++
		}
	}
	if err != nil {
		return written, fmt.Errorf("naokifile_profile: save: %w", err)
	}
	return written, nil
}

func logProfile(log output.Logger, cmd ProfileCommand, res ProfileResult, err error) {
	fields := domainlog.Fields(
		"repository_id", cmd.RepoID, "job_id", cmd.JobID, "trigger", cmd.Trigger,
		"sections_written", res.Written, "iterations", res.Iterations,
		"seconds", int(res.Duration.Round(time.Second)/time.Second), "stop_reason", res.StopReason,
	)
	switch {
	case err != nil:
		log.Log(domainlog.NewWarn("naokifile_profile: repository profile failed", fields, domainlog.Field("error", err.Error())))
	case res.Skipped != "":
		log.Log(domainlog.NewInfo("naokifile_profile: repository profile skipped", fields, domainlog.Field("reason", res.Skipped)))
	case res.Written == 0:
		log.Log(domainlog.NewWarn("naokifile_profile: repository profile not saved", fields))
	default:
		log.Log(domainlog.NewInfo("naokifile_profile: repository profile written", fields))
	}
}

func profileLog(l output.Logger) output.Logger {
	if l == nil {
		return output.Discard
	}
	return l
}

// saveNudge counts the reading calls of one profile run.
type saveNudge struct {
	mu    sync.Mutex
	used  int
	limit int
	buf   *memorytools.RepoProfileBuffer
}

// nudgedTool appends a reminder to save to every reading result once the
// run is close to its budget and nothing has been saved yet.
type nudgedTool struct {
	agentlooptools.Tool
	n *saveNudge
}

func (t nudgedTool) Execute(ctx context.Context, call output.LLMToolCall) (agentlooptools.ToolOutput, error) {
	out, err := t.Tool.Execute(ctx, call)
	if err != nil {
		return out, err
	}
	t.n.mu.Lock()
	t.n.used++
	left := t.n.limit - t.n.used
	t.n.mu.Unlock()
	if left <= profileSaveNudgeAt && t.n.buf.Empty() {
		out.Content += fmt.Sprintf("\n\n[About %d reading calls left and nothing is saved yet. Call set_repo_profile now with what you know; you can refine it afterwards.]", max(left, 0))
	}
	return out, nil
}

// withSaveNudge wraps the reading tools and appends the saving tool as is.
func withSaveNudge(buf *memorytools.RepoProfileBuffer, limit int, reading ...agentlooptools.Tool) func(agentlooptools.Tool) []agentlooptools.Tool {
	n := &saveNudge{limit: limit, buf: buf}
	return func(save agentlooptools.Tool) []agentlooptools.Tool {
		tools := make([]agentlooptools.Tool, 0, len(reading)+1)
		for _, t := range reading {
			tools = append(tools, nudgedTool{Tool: t, n: n})
		}
		return append(tools, save)
	}
}
