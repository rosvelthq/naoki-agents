// Package appvarsreload coordinates serialized, atomic runtime revision reloads.
package appvarsreload

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/service/core/application/interfaces"
	domain "naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
)

type AppvarsReloadService struct {
	source   output.AppvarsSource
	registry *domain.Registry
	mu       sync.Mutex
}

var _ interfaces.AppvarsReloadService = (*AppvarsReloadService)(nil)

func NewService(source output.AppvarsSource, registry *domain.Registry) interfaces.AppvarsReloadService {
	if source == nil || registry == nil {
		panic("appvarsreload: source and registry are required")
	}
	return &AppvarsReloadService{source: source, registry: registry}
}

func (s *AppvarsReloadService) Reload(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := s.source.LoadAppvars(ctx)
	if err != nil {
		return fmt.Errorf("appvarsreload: load snapshot: %w", err)
	}
	if err := s.registry.Replace(data); err != nil {
		return fmt.Errorf("appvarsreload: validate snapshot: %w", err)
	}
	return nil
}
