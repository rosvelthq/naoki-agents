// Package slogadapter implements [output.Logger] using the standard library [log/slog].
package slogadapter

import (
	"encoding/json"
	"log/slog"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// Adapter implements [output.Logger] using [log/slog].
type Adapter struct {
	log  *slog.Logger
	mods []func(domainlog.Unknown) domainlog.Unknown
}

var _ output.Logger = (*Adapter)(nil)

// New returns a logger that writes domain logs through slog.
// If log is nil, [Adapter.Log] is a no-op.
func New(log *slog.Logger) *Adapter {
	return &Adapter{log: log}
}

// With returns a child logger that applies mod after any parent modifiers.
func (a *Adapter) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	child := &Adapter{log: a.log}
	child.mods = append(append([]func(domainlog.Unknown) domainlog.Unknown{}, a.mods...), mod)
	return child
}

// Log applies accumulated modifiers, snapshots the entry, and emits via slog.
// The slog message is [encoding/json.Marshal] of the [domainlog.Entry] snapshot.
func (a *Adapter) Log(wl domainlog.Writable) {
	if a.log == nil || wl == nil {
		return
	}
	applied := domainlog.Apply(wl, a.mods)
	entry := domainlog.Snapshot(applied)
	b, _ := json.Marshal(entry)
	msg := string(b)

	switch applied.(type) {
	case domainlog.Debug:
		a.log.Debug(msg)
	case domainlog.Info:
		a.log.Info(msg)
	case domainlog.Warn:
		a.log.Warn(msg)
	case domainlog.Error:
		a.log.Error(msg)
	default:
		a.log.Info(msg)
	}
}
