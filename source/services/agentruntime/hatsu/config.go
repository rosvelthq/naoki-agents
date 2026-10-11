package hatsu

import (
	"time"

	"naokiagents/services/agentruntime"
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

	CompactionThresholdBytes int
	KeepRecentToolResults    int
	ReusablePrefix           bool

	// InterruptPollEvery is how often a running LLM call checks for an
	// interrupt requested on another replica.
	InterruptPollEvery time.Duration

	// The engine knows no tool by name; the host describes its catalog.
	//
	// ReadOnlyTools may run in parallel within one batch: a batch made only of
	// them executes concurrently, anything else runs in order.
	ReadOnlyTools []string
	// ProductiveTools only count as progress for the stall detector when they
	// touch a path not seen before (reading the same file again is not
	// progress). Every other tool always counts. ProductivePathArgs are the
	// argument names that carry that path, first non-empty wins.
	ProductiveTools    []string
	ProductivePathArgs []string
	// PinnedTool's latest result survives compaction (the agent's plan).
	PinnedTool string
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
		InterruptPollEvery:       2 * time.Second,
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
	if c.InterruptPollEvery <= 0 {
		c.InterruptPollEvery = d.InterruptPollEvery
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

func (c Config) merge(o agentruntime.RunOptions) Config {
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
