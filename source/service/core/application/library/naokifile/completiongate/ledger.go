package completiongate

import "sync"

// Ledger records what the agent verified about a workspace NAOKIFILE, pinned to
// the document hash it verified.
//
// The pin is the whole point. A BUILD that went green over one set of bytes
// says nothing about the bytes on disk after the next edit, so observing a new
// hash for a workspace drops every result recorded against the old one. Without
// that, an agent could validate, break the file, and still walk through the
// gate on stale evidence.
//
// One run owns one Ledger; tools write to it from the agent loop, so it is
// guarded by a mutex.
type Ledger struct {
	mu          sync.Mutex
	byWorkspace map[string]Verification
}

func NewLedger() *Ledger {
	return &Ledger{byWorkspace: make(map[string]Verification)}
}

// pinned returns the entry for a workspace, resetting it when the hash moved.
// Callers hold the mutex.
func (l *Ledger) pinned(workspace, documentHash string) Verification {
	current, ok := l.byWorkspace[workspace]
	if !ok || current.DocumentHash != documentHash {
		return Verification{DocumentHash: documentHash}
	}
	return current
}

// RecordValidated notes a successful parse+validate, and whether the document
// configures CHECK — which is what decides if SMOKE is required later.
func (l *Ledger) RecordValidated(workspace, documentHash string, hasCheckScript bool) {
	if l == nil || workspace == "" || documentHash == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.pinned(workspace, documentHash)
	v.Validated = true
	v.HasCheckScript = hasCheckScript
	l.byWorkspace[workspace] = v
}

// RecordBuild notes the outcome of a BUILD over the pinned document.
func (l *Ledger) RecordBuild(workspace, documentHash string, passed bool) {
	l.record(workspace, documentHash, func(v *Verification) { v.BuildPassed = passed })
}

// RecordSmoke notes the outcome of a SMOKE over the pinned document.
func (l *Ledger) RecordSmoke(workspace, documentHash string, passed bool) {
	l.record(workspace, documentHash, func(v *Verification) { v.SmokePassed = passed })
}

func (l *Ledger) record(workspace, documentHash string, apply func(*Verification)) {
	if l == nil || workspace == "" || documentHash == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	v := l.pinned(workspace, documentHash)
	apply(&v)
	l.byWorkspace[workspace] = v
}

// Verification returns what is currently proven for a workspace. The zero value
// means nothing was verified, which fails the gate.
func (l *Ledger) Verification(workspace string) Verification {
	if l == nil {
		return Verification{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.byWorkspace[workspace]
}
