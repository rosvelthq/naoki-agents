package memoryuse

import (
	"sync"
	"testing"

	"naokiagents/service/core/application/services/memory/memorytest"
)

func TestCollectorDeduplicatesConcurrentValidIDs(t *testing.T) {
	t.Parallel()
	collector := NewCollector()
	first, second := memorytest.ID(1), memorytest.ID(2)

	var group sync.WaitGroup
	for range 100 {
		group.Add(1)
		go func() {
			defer group.Done()
			collector.Use(first)
			collector.Use(second)
			collector.Use("not-a-uuid")
			collector.Use(" " + first)
		}()
	}
	group.Wait()

	got := collector.IDs()
	if len(got) != 2 || got[0] != first || got[1] != second {
		t.Fatalf("ids = %v, want [%s %s]", got, first, second)
	}
}
