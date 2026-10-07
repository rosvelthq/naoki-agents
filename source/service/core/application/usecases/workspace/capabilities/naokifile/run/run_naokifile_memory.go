package run

import (
	"context"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/memory/lesson"
	"naokiagents/service/core/application/library/memory/stacktags"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/memorytools"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// listingCommand lists the files that say what kind of repository this is: the
// root and, for monorepos, apps/* and packages/*. Nothing here knows a stack.
const listingCommand = `cd /workspace && find . -maxdepth 3 -type f -not -path './.git/*' -not -path '*/node_modules/*' 2>/dev/null | head -n 3000`

// memoryRun is the memory of one agent run. It is nil when memory is off, and
// every method is a no-op on nil, so the run reads the same either way.
type memoryRun struct {
	svc             interfaces.NaokifileMemoryService
	scope           interfaces.NaokifileMemoryScope
	tags            []string
	jobID           string
	log             output.Logger
	used            map[string]struct{}
	head            string
	wantMap         bool
	repoDocsPresent bool
	mapBuffer       memorytools.RepoMapBuffer
}

// startMemory prepares memory for a run, or returns nil: no service wired, or a
// job with no organization.
func (u *UseCase) startMemory(ctx context.Context, cmd Command, log output.Logger, env unit.Executor) *memoryRun {
	if u.memory == nil || strings.TrimSpace(cmd.OrganizationID) == "" {
		return nil
	}
	m := &memoryRun{
		svc:   u.memory,
		scope: interfaces.NaokifileMemoryScope{OrganizationID: cmd.OrganizationID, RepositoryID: cmd.RepoID},
		jobID: cmd.JobID,
		log:   log,
		used:  make(map[string]struct{}),
	}
	m.tags = detectTags(ctx, env, log)
	if res, err := env.Exec(ctx, []string{"git", "-C", "/workspace", "rev-parse", "HEAD"}, "/"); err == nil && res.ExitCode == 0 {
		m.head = strings.TrimSpace(res.Stdout)
		if m.head != "" {
			want, err := m.svc.WantMap(ctx, m.scope, m.head)
			if err != nil {
				log.Log(domainlog.NewWarn("naokifileagent: memory: cannot decide whether repository map is current", domainlog.Fields("error", err.Error())))
			} else {
				m.wantMap = want
			}
		}
	}
	if m.wantMap {
		m.repoDocsPresent = hasRepoDocs(ctx, env)
	}
	log.Log(domainlog.NewInfo("naokifileagent: memory enabled", domainlog.Fields("tags", m.tags)))
	return m
}

func hasRepoDocs(ctx context.Context, env unit.Executor) bool {
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", `cd /workspace && find . \( -name AGENTS.md -o -name CLAUDE.md -o -name .cursorrules -o -path './.cursor/rules/*' -o -path './.github/copilot-instructions.md' \) -type f -print -quit`}, "/")
	return err == nil && res.ExitCode == 0 && strings.TrimSpace(res.Stdout) != ""
}

func detectTags(ctx context.Context, env unit.Executor, log output.Logger) []string {
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", listingCommand}, "/")
	if err != nil || res.ExitCode != 0 {
		log.Log(domainlog.NewWarn("naokifileagent: memory: cannot list the repository; no stack tags"))
		return nil
	}
	return stacktags.Detect(strings.Split(res.Stdout, "\n"))
}

// section is the prompt block, "" when memory has nothing or failed to load.
func (m *memoryRun) section(ctx context.Context) string {
	if m == nil {
		return ""
	}
	s, err := m.svc.Section(ctx, m.scope, m.tags)
	if err != nil {
		m.log.Log(domainlog.NewWarn("naokifileagent: memory: running without it",
			domainlog.Fields("error", err.Error())))
		return ""
	}
	if s != "" {
		if ids, err := m.svc.PromptNoteIDs(ctx, m.scope); err != nil {
			m.log.Log(domainlog.NewWarn("naokifileagent: memory: cannot track prompt notes", domainlog.Fields("error", err.Error())))
		} else {
			for _, id := range ids {
				m.used[id] = struct{}{}
			}
		}
	}
	if m.wantMap {
		s += "\nThis repository has no up-to-date map: before you finish, call set_repo_map once with what you learned while exploring.\n"
	}
	if s == "" {
		return ""
	}
	return "\n" + s
}

func (m *memoryRun) tools() []agentlooptools.Tool {
	if m == nil {
		return nil
	}
	tools := []agentlooptools.Tool{
		memorytools.NewSearch(m.svc, m.scope, m.tags),
		memorytools.NewReadWithUse(m.svc, m.scope, func(id string) { m.used[id] = struct{}{} }),
	}
	if m.wantMap {
		tools = append(tools, memorytools.NewSetRepoMap(&m.mapBuffer, m.repoDocsPresent))
	}
	return tools
}

func (m *memoryRun) finish(ctx context.Context, outcome interfaces.NaokifileRunOutcome) {
	if m == nil {
		return
	}
	if strings.TrimSpace(m.mapBuffer.Map) != "" {
		res, err := m.svc.RecordRepositoryMap(ctx, interfaces.NaokifileRepositoryMapRequest{Scope: m.scope, JobID: m.jobID,
			Map: m.mapBuffer.Map, RepoDocsSummary: m.mapBuffer.RepoDocsSummary, Anchor: m.head, Tags: m.tags})
		if err != nil {
			m.log.Log(domainlog.NewWarn("naokifileagent: memory: repository map not saved", domainlog.Fields("error", err.Error())))
		} else if !res.Map.Written {
			m.log.Log(domainlog.NewInfo("naokifileagent: memory: repository map skipped", domainlog.Fields("reason", res.Map.Reason)))
		}
	}
	ids := make([]string, 0, len(m.used))
	for id := range m.used {
		ids = append(ids, id)
	}
	if err := m.svc.RecordUse(ctx, m.scope, ids, outcome); err != nil {
		m.log.Log(domainlog.NewWarn("naokifileagent: memory: usage counters not saved", domainlog.Fields("error", err.Error())))
	}
}

// recordSuccess leaves "How this repository runs" for the repository.
func (u *UseCase) recordSuccess(ctx context.Context, m *memoryRun, state *agenthelpers.LoopState) {
	if m == nil {
		return
	}
	canonical := state.LastCanonical()
	parsed, err := u.parser.Parse(ctx, canonical)
	if err != nil {
		m.log.Log(domainlog.NewWarn("naokifileagent: memory: final NAOKIFILE not readable; no lesson",
			domainlog.Fields("error", err.Error())))
		return
	}
	m.record(ctx, lesson.Success(parsed.Naokifile, state.Failures()), lesson.Anchor(canonical), lesson.TitleDidNotRun)
}

// recordFailure leaves "What did not work here" when the run tried and failed.
func (u *UseCase) recordFailure(ctx context.Context, m *memoryRun, state *agenthelpers.LoopState) {
	if m == nil || len(state.Failures()) == 0 {
		return
	}
	m.record(ctx, lesson.Failure(state.Failures()), lesson.Anchor(state.LastCanonical()))
}

// record never fails the job: memory is a help, not a step.
func (m *memoryRun) record(ctx context.Context, n lesson.Note, anchor string, replaces ...string) {
	res, err := m.svc.RecordLesson(ctx, interfaces.NaokifileLessonRequest{
		Scope: m.scope, JobID: m.jobID, Title: n.Title, Body: n.Body, Anchor: anchor, Tags: m.tags,
		Replaces: replaces,
	})
	switch {
	case err != nil:
		m.log.Log(domainlog.NewWarn("naokifileagent: memory: lesson not saved",
			domainlog.Fields("error", err.Error(), "written", res.Written)))
	case !res.Written:
		m.log.Log(domainlog.NewInfo("naokifileagent: memory: lesson skipped",
			domainlog.Fields("title", n.Title, "reason", res.Reason)))
	default:
		m.log.Log(domainlog.NewInfo("naokifileagent: memory: lesson saved",
			domainlog.Fields("title", n.Title, "note_id", res.NoteID)))
	}
}
