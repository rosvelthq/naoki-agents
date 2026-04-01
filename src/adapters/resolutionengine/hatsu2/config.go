package hatsu2

import "time"

// Config controls the hatsu2 engine loop.
type Config struct {
	Model               string        // LLM model identifier
	Temperature         float64       // LLM sampling temperature (0 = deterministic)
	MaxLLMRetries       int           // retry attempts for transient LLM errors
	LLMRetryBaseDelay   time.Duration // initial back-off delay (doubles each attempt)
	LLMRetryMaxDelay    time.Duration // ceiling on back-off delay
	LLMTimeout          time.Duration // single LLM call timeout
	ToolTimeout         time.Duration // single tool execution timeout
	OverallTimeout      time.Duration // entire Run() wall-clock limit
	MaxToolRetries      int           // per-tool consecutive failure limit
	MaxConcurrentTools  int           // semaphore width for read-only fan-out
	CompactAtRatio      float64       // compact conversation at this fraction of budget
	MaxCompactions      int           // stop compacting after this many
	KeepRecentMessages  int           // messages preserved during compaction
	StallThreshold      int           // identical-call count before stall nudge
	NoProgressThreshold int           // iterations without meaningful output change
}

// DefaultConfig returns production defaults.
// The loop has no iteration cap — it runs until the LLM stops requesting
// tools, the token budget is exhausted, the overall timeout fires, or the
// stall detector aborts.
// The model decides when it is done, not an arbitrary counter.
func DefaultConfig() Config {
	return Config{
		Model:               "deepseek-chat",
		Temperature:         0.3,
		MaxLLMRetries:       10,
		LLMRetryBaseDelay:   500 * time.Millisecond,
		LLMRetryMaxDelay:    32 * time.Second,
		LLMTimeout:          2 * time.Minute,
		ToolTimeout:         30 * time.Second,
		OverallTimeout:      30 * time.Minute,
		MaxToolRetries:      3,
		MaxConcurrentTools:  10,
		CompactAtRatio:      0.75,
		MaxCompactions:      3,
		KeepRecentMessages:  6,
		StallThreshold:      3,
		NoProgressThreshold: 5,
	}
}
