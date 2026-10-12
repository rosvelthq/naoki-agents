package runtimesettings

import (
	"errors"
	"fmt"
	"time"
)

const (
	MinimumPreviewTTLMinutes = 15
	MaximumPreviewTTLMinutes = 1440
)

var ErrInvalid = errors.New("invalid organization runtime settings")

type Settings struct {
	PreviewTTLMinutes *int
}

func (s Settings) Validate() error {
	if s.PreviewTTLMinutes == nil {
		return nil
	}
	minutes := *s.PreviewTTLMinutes
	if minutes < MinimumPreviewTTLMinutes || minutes > MaximumPreviewTTLMinutes {
		return fmt.Errorf("%w: preview_ttl_minutes must be between %d and %d", ErrInvalid, MinimumPreviewTTLMinutes, MaximumPreviewTTLMinutes)
	}
	return nil
}

func (s Settings) PreviewTTL(fallback time.Duration) time.Duration {
	if s.PreviewTTLMinutes == nil {
		return fallback
	}
	return time.Duration(*s.PreviewTTLMinutes) * time.Minute
}
