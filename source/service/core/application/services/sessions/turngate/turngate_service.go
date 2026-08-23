package turngate

import (
	"sync"

	"naokiagents/service/core/application/interfaces"
)

type service struct {
	mu    sync.Mutex
	seq   uint64
	turns map[string]turnEntry
}

type turnEntry struct {
	cancel func()
	seq    uint64
}

var _ interfaces.TurngateService = (*service)(nil)

func NewService() interfaces.TurngateService {
	return &service{turns: make(map[string]turnEntry)}
}
