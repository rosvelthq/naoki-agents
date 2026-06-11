package dependencyanalyzer

import (
	"fmt"
	"sync"
	"time"

	"naokiagents/service/core/domain/vcs"
)

const prFileCacheTTL = 60 * time.Second

type prFileCache struct {
	mu    sync.Mutex
	items map[string]prFileCacheEntry
}

type prFileCacheEntry struct {
	files []vcs.PRFile
	until time.Time
}

func newPRFileCache() *prFileCache {
	return &prFileCache{items: make(map[string]prFileCacheEntry)}
}

func (c *prFileCache) Get(key string) ([]vcs.PRFile, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.items[key]
	if !ok || time.Now().After(ent.until) {
		delete(c.items, key)
		return nil, false
	}
	return ent.files, true
}

func (c *prFileCache) Set(key string, files []vcs.PRFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = prFileCacheEntry{files: files, until: time.Now().Add(prFileCacheTTL)}
}

func prFileCacheKey(owner, repo string, prNumber int) string {
	return fmt.Sprintf("%s/%s#%d", owner, repo, prNumber)
}
