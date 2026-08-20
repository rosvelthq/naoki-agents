package config

import (
	"fmt"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

const (
	defaultSessionsWallMinutes  = 60
	defaultSessionsLeaseMinutes = 65
	defaultAgenticWallMinutes   = 60
	defaultAgenticLeaseMinutes  = 65
	defaultChatWallMinutes      = 10
	defaultChatLeaseMinutes     = 10
	defaultExecutionWallClock   = time.Hour
)

// LiveSessionsBudgets reads sessions wall-clock / lease from the current env
// overlay (process env + apv_entries). Call per turn so APV reload applies
// without restart. Chat stays on its own shorter defaults.
func LiveSessionsBudgets() (wallClock, lease time.Duration, err error) {
	timeout, leaseMin, err := loadMinutePair(
		"INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT", defaultSessionsWallMinutes,
		"INTERNAL:SESSIONS:MAX_MINUTES_LEASE", defaultSessionsLeaseMinutes,
	)
	if err != nil {
		return 0, 0, err
	}
	return time.Duration(timeout) * time.Minute, time.Duration(leaseMin) * time.Minute, nil
}

// LiveAgenticBudgets is the agentic counterpart of LiveSessionsBudgets.
func LiveAgenticBudgets() (wallClock, lease time.Duration, err error) {
	timeout, leaseMin, err := loadMinutePair(
		"INTERNAL:AGENTIC:MAX_MINUTES_TIMEOUT", defaultAgenticWallMinutes,
		"INTERNAL:AGENTIC:MAX_MINUTES_LEASE", defaultAgenticLeaseMinutes,
	)
	if err != nil {
		return 0, 0, err
	}
	return time.Duration(timeout) * time.Minute, time.Duration(leaseMin) * time.Minute, nil
}

// LiveChatBudgets keeps the interactive Q&A surface on a short cap (default 10m).
func LiveChatBudgets() (wallClock, lease time.Duration, err error) {
	timeout, leaseMin, err := loadMinutePair(
		"INTERNAL:CHAT:MAX_MINUTES_TIMEOUT", defaultChatWallMinutes,
		"INTERNAL:CHAT:MAX_MINUTES_LEASE", defaultChatLeaseMinutes,
	)
	if err != nil {
		return 0, 0, err
	}
	return time.Duration(timeout) * time.Minute, time.Duration(leaseMin) * time.Minute, nil
}

// LiveExecutionWallClock reads the ticket-execution watchdog (default 1h).
func LiveExecutionWallClock() (time.Duration, error) {
	raw := env.GetString("PRESENTATION:WORKERS:EXECUTION:MAX_WALLCLOCK").Default(defaultExecutionWallClock.String())
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: invalid duration %q", env.ResolveKey("PRESENTATION:WORKERS:EXECUTION:MAX_WALLCLOCK"), raw)
	}
	return d, nil
}

func loadMinutePair(timeoutKey string, timeoutDefault int, leaseKey string, leaseDefault int) (timeout, lease int, err error) {
	timeout, err = env.GetInt(timeoutKey).PositiveDefault(timeoutDefault)
	if err != nil {
		return 0, 0, err
	}
	lease, err = env.GetInt(leaseKey).PositiveDefault(leaseDefault)
	if err != nil {
		return 0, 0, err
	}
	if lease < timeout {
		return 0, 0, fmt.Errorf("%s (%d) must be >= %s (%d)",
			env.ResolveKey(leaseKey), lease, env.ResolveKey(timeoutKey), timeout)
	}
	return timeout, lease, nil
}
