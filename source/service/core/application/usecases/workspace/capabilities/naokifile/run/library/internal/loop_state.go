package internal

import (
	"context"

	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/commit"
	"naokiagents/service/core/ports/output"
)

// LoopState is volatile storage and done-tool bookkeeping for one agent run.
type LoopState struct {
	repoID         string
	repoShortName  string
	logger         output.Logger
	volatile       []byte
	maxSetFailures int
	setFailures    int
	buildNote      string
	lastFailure    string
	failures       []string
	lastCanonical  []byte
	terminalErr    error
	commit         *commit.UseCase
}

// NewLoopState wires per-run state for set_naokifile.
func NewLoopState(
	repoID, repoShortName string,
	log output.Logger,
	initialVolatile []byte,
	maxSetFailures int,
	commit *commit.UseCase,
) *LoopState {
	return &LoopState{
		repoID:         repoID,
		repoShortName:  repoShortName,
		logger:         log,
		volatile:       initialVolatile,
		maxSetFailures: maxSetFailures,
		commit:         commit,
	}
}

func (s *LoopState) SetCanonical(b []byte) { s.volatile = b }

func (s *LoopState) Volatile() []byte      { return s.volatile }
func (s *LoopState) RepoID() string        { return s.repoID }
func (s *LoopState) RepoShortName() string { return s.repoShortName }
func (s *LoopState) Logger() output.Logger { return s.logger }

func (s *LoopState) RecordSuccess(note string) { s.buildNote = note }

func (s *LoopState) RecordTerminal(err error) { s.terminalErr = err }

func (s *LoopState) RecordFailure(summary string) {
	s.lastFailure = summary
	s.failures = append(s.failures, summary)
}

// Failures are the summaries recorded so far, most recent first.
func (s *LoopState) Failures() []string {
	out := make([]string, len(s.failures))
	for i, f := range s.failures {
		out[len(s.failures)-1-i] = f
	}
	return out
}

// RecordCanonical remembers the NAOKIFILE about to be committed.
func (s *LoopState) RecordCanonical(b []byte) { s.lastCanonical = b }

// LastCanonical is the last NAOKIFILE sent through the committer: the final one
// when the run succeeded, the last one tried otherwise (nil when none got that far).
func (s *LoopState) LastCanonical() []byte { return s.lastCanonical }

func (s *LoopState) SetFailures() int    { return s.setFailures }
func (s *LoopState) MaxSetFailures() int { return s.maxSetFailures }

func (s *LoopState) IncrementSetFailures() { s.setFailures++ }

// BuildNote is set when done succeeds.
func (s *LoopState) BuildNote() string { return s.buildNote }

func (s *LoopState) LastFailure() string { return s.lastFailure }

// TerminalErr is set on non-retryable failures (e.g. awaiting_configuration).
func (s *LoopState) TerminalErr() error { return s.terminalErr }

// Execute implements [setnaokifile.Committer]: persist, build, verify, publish, smoke.
func (s *LoopState) Execute(ctx context.Context, repoID string, canonical []byte, log output.Logger) (string, error) {
	return s.CommitVolatile(ctx, repoID, canonical, log)
}

func (s *LoopState) CommitVolatile(ctx context.Context, repoID string, canonical []byte, log output.Logger) (string, error) {
	s.RecordCanonical(canonical)
	res, err := s.commit.Execute(ctx, commit.Command{
		RepoID: repoID, CanonicalYAML: canonical, Log: log,
	})
	if err != nil {
		return "", err
	}
	return res.Note, nil
}
