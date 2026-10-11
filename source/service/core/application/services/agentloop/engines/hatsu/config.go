package hatsu

import (
	"time"

	"naokiagents/service/core/application/services/agentloop"
)

type Config struct {
	Model               string
	Temperature         float64
	MaxIterations       int
	MaxTokens           int
	MaxWallClock        time.Duration
	MaxToolFailures     int
	StallThreshold      int
	NoProgressThreshold int

	// ReasoningLevel is the per-surface dial handed to the provider on every
	// send: LOW | MEDIUM | HIGH, empty keeps the model's catalogue default.
	// It lives here because the right amount of thinking is a property of the
	// work a surface does, not of the model it happens to use.
	ReasoningLevel string

	CompactionThresholdBytes int
	KeepRecentToolResults    int
	ReusablePrefix           bool
}

func DefaultConfig() Config {
	return Config{
		Temperature:              0.3,
		MaxIterations:            200,
		MaxWallClock:             30 * time.Minute,
		MaxToolFailures:          3,
		StallThreshold:           3,
		NoProgressThreshold:      5,
		CompactionThresholdBytes: 0,
		KeepRecentToolResults:    8,
		ReusablePrefix:           false,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.Temperature == 0 {
		c.Temperature = d.Temperature
	}
	if c.MaxIterations == 0 {
		c.MaxIterations = d.MaxIterations
	}
	if c.MaxWallClock == 0 {
		c.MaxWallClock = d.MaxWallClock
	}
	if c.MaxToolFailures == 0 {
		c.MaxToolFailures = d.MaxToolFailures
	}
	if c.StallThreshold == 0 {
		c.StallThreshold = d.StallThreshold
	}
	if c.NoProgressThreshold == 0 {
		c.NoProgressThreshold = d.NoProgressThreshold
	}
	if c.CompactionThresholdBytes == 0 {
		c.CompactionThresholdBytes = d.CompactionThresholdBytes
	}
	if c.KeepRecentToolResults == 0 {
		c.KeepRecentToolResults = d.KeepRecentToolResults
	}
	return c
}

func (c Config) merge(o agentloop.RunOptions) Config {
	out := c
	if o.Model != "" {
		out.Model = o.Model
	}
	if o.MaxIterations != 0 {
		out.MaxIterations = o.MaxIterations
	}
	if o.MaxTokens != 0 {
		out.MaxTokens = o.MaxTokens
	}
	if o.MaxWallClock != 0 {
		out.MaxWallClock = o.MaxWallClock
	}
	if o.MaxToolFailures != 0 {
		out.MaxToolFailures = o.MaxToolFailures
	}
	if o.StallThreshold != 0 {
		out.StallThreshold = o.StallThreshold
	}
	if o.NoProgressThreshold != 0 {
		out.NoProgressThreshold = o.NoProgressThreshold
	}
	return out.withDefaults()
}
