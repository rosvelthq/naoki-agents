// Package platformseeding keeps mem_plt_memories equal to the notes shipped in
// the binary.
package platformseeding

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

type PlatformSeedingService struct {
	seeder output.PlatformNoteSeeder
	seeds  []memory.PlatformNote
}

var _ interfaces.PlatformSeedingService = (*PlatformSeedingService)(nil)

// NewService takes the parsed seeds so the service does not know where they
// live; wiring passes the embedded set.
func NewService(seeder output.PlatformNoteSeeder, seeds []memory.PlatformNote) interfaces.PlatformSeedingService {
	if seeder == nil {
		panic("platformseeding: seeder is required")
	}
	return &PlatformSeedingService{seeder: seeder, seeds: seeds}
}

func (s *PlatformSeedingService) Sync(ctx context.Context) (interfaces.PlatformSeedResult, error) {
	if len(s.seeds) == 0 {
		return interfaces.PlatformSeedResult{}, errors.New("platformseeding: no seeds; refusing to archive every platform note")
	}
	keys := make([]string, len(s.seeds))
	for i, n := range s.seeds {
		keys[i] = n.SourceKey
	}

	var res interfaces.PlatformSeedResult
	acquired, err := s.seeder.WithSeedLock(ctx, func(ctx context.Context) error {
		for _, n := range s.seeds {
			changed, err := s.seeder.UpsertBySourceKey(ctx, n)
			if err != nil {
				return err
			}
			if changed {
				res.Upserted++
			}
		}
		archived, err := s.seeder.ArchiveMissing(ctx, keys)
		if err != nil {
			return err
		}
		res.Archived = archived
		return nil
	})
	if err != nil {
		return interfaces.PlatformSeedResult{}, fmt.Errorf("sync platform notes: %w", err)
	}
	if !acquired {
		return interfaces.PlatformSeedResult{Skipped: true}, nil
	}
	return res, nil
}
