package internal

import (
	"context"

	"naokiagents/service/core/application/usecases/workspace/commit_volatile_naokifile"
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
	terminalErr    error
	commit         *commit_volatile_naokifile.UseCase
}

// NewLoopState wires per-run state for set_naokifile.
func NewLoopState(
	repoID, repoShortName string,
	log output.Logger,
	initialVolatile []byte,
	maxSetFailures int,
	commit *commit_volatile_naokifile.UseCase,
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

func (s *LoopState) SetFailures() int    { return s.setFailures }
func (s *LoopState) MaxSetFailures() int { return s.maxSetFailures }

func (s *LoopState) IncrementSetFailures() { s.setFailures++ }

// BuildNote is set when done succeeds.
func (s *LoopState) BuildNote() string { return s.buildNote }

// TerminalErr is set on non-retryable failures (e.g. awaiting_configuration).
func (s *LoopState) TerminalErr() error { return s.terminalErr }

// Execute implements [setnaokifile.Committer]: persist, build, verify, publish, smoke.
func (s *LoopState) Execute(ctx context.Context, repoID string, canonical []byte, log output.Logger) (string, error) {
	return s.CommitVolatile(ctx, repoID, canonical, log)
}

func (s *LoopState) CommitVolatile(ctx context.Context, repoID string, canonical []byte, log output.Logger) (string, error) {
	res, err := s.commit.Execute(ctx, commit_volatile_naokifile.Command{
		RepoID: repoID, CanonicalYAML: canonical, Log: log,
	})
	if err != nil {
		return "", err
	}
	return res.Note, nil
}
