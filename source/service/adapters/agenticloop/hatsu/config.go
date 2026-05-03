package hatsu

import "time"

// Config tunes the loop. Zero-valued fields fall back to
// [DefaultConfig].
type Config struct {
	// Model is the LLM model identifier passed to the agent. Empty
	// uses the adapter's default.
	Model string

	// Temperature is the sampling temperature for LLM calls. Zero
	// passes through as adapter default.
	Temperature float64

	// MaxIterations caps the number of LLM round-trips per attempt.
	MaxIterations int

	// MaxTokens caps the cumulative summed Usage.TotalTokens across
	// loop iterations (not the provider context window). Zero means no
	// token cap — the EXECUTION bootstrap sets a permissive default
	// explicitly.
	MaxTokens int

	// MaxWallClock caps the entire Run wall clock.
	MaxWallClock time.Duration

	// LLMTimeout caps a single SendMessage call.
	LLMTimeout time.Duration

	// MaxLLMRetries is the per-call retry attempts for transient
	// provider errors. The adapter's own retry layer may also apply;
	// this is the loop-level guard above it.
	MaxLLMRetries int

	// LLMRetryBaseDelay / LLMRetryMaxDelay shape the exponential
	// back-off between LLM retries.
	LLMRetryBaseDelay time.Duration
	LLMRetryMaxDelay  time.Duration

	// MaxToolFailures is the per-(name,args) consecutive failure
	// count after which the loop aborts with StoppedReasonToolError.
	MaxToolFailures int

	// StallThreshold is the identical-call count before a stall nudge
	// fires.
	StallThreshold int

	// NoProgressThreshold is the iterations-without-meaningful-output
	// count before a stall nudge fires.
	NoProgressThreshold int
}

// DefaultConfig returns the v1 production defaults.
func DefaultConfig() Config {
	return Config{
		Temperature:         0.3,
		MaxIterations:       200,
		MaxWallClock:        30 * time.Minute,
		LLMTimeout:          2 * time.Minute,
		MaxLLMRetries:       6,
		LLMRetryBaseDelay:   500 * time.Millisecond,
		LLMRetryMaxDelay:    16 * time.Second,
		MaxToolFailures:     3,
		StallThreshold:      3,
		NoProgressThreshold: 5,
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
	if c.LLMTimeout == 0 {
		c.LLMTimeout = d.LLMTimeout
	}
	if c.MaxLLMRetries == 0 {
		c.MaxLLMRetries = d.MaxLLMRetries
	}
	if c.LLMRetryBaseDelay == 0 {
		c.LLMRetryBaseDelay = d.LLMRetryBaseDelay
	}
	if c.LLMRetryMaxDelay == 0 {
		c.LLMRetryMaxDelay = d.LLMRetryMaxDelay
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
	return c
}
