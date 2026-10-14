// Package memoryuse collects and records organization-memory use for one turn.
package memoryuse

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

// Collector is safe for concurrent tool calls in one turn.
type Collector struct {
	mu  sync.Mutex
	ids map[string]struct{}
}

func NewCollector() *Collector {
	return &Collector{ids: make(map[string]struct{})}
}

// Use remembers a delivered organization note. Invalid ids cannot reach the
// counter batch, which also keeps tool input from becoming database work.
func (c *Collector) Use(id string) {
	id = strings.TrimSpace(id)
	if c == nil || !memory.IsID(id) {
		return
	}
	c.mu.Lock()
	c.ids[id] = struct{}{}
	c.mu.Unlock()
}

// IDs returns a stable, deduplicated snapshot for the end-of-turn batch.
func (c *Collector) IDs() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make([]string, 0, len(c.ids))
	for id := range c.ids {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Deltas turns a raw list into one use delta per valid note. It is shared with
// NAOKIFILE, which adds its own outcome-based helpful/harmful values.
func Deltas(ids []string, now time.Time) []memory.CounterDelta {
	collector := NewCollector()
	for _, id := range ids {
		collector.Use(id)
	}
	ids = collector.IDs()
	deltas := make([]memory.CounterDelta, 0, len(ids))
	for _, id := range ids {
		deltas = append(deltas, memory.CounterDelta{NoteID: id, Uses: 1, UsedAt: now})
	}
	return deltas
}

// Record writes one use delta per valid note, once for the turn. It never
// sets helpful or harmful: non-NAOKIFILE turns have no reliable outcome signal.
func Record(ctx context.Context, repo output.OrgNoteRepository, organizationID string, ids []string, now time.Time) error {
	deltas := Deltas(ids, now)
	if len(deltas) == 0 {
		return nil
	}
	return repo.ApplyCounters(ctx, organizationID, deltas)
}
