package muttsu1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"naokiagents/core/ports"
)

// StallType indicates the kind of stall detected.
type StallType string

const (
	StallNone       StallType = ""
	StallSpinning   StallType = "spinning"   // Same tool call repeated
	StallNoProgress StallType = "no_progress" // No productive actions
)

// RecoveryLevel indicates how aggressive the recovery attempt should be.
type RecoveryLevel int

const (
	RecoveryNudge     RecoveryLevel = 1 // Gentle reminder to change approach
	RecoveryInsistent RecoveryLevel = 2 // Stronger push to take action
	RecoveryFinal     RecoveryLevel = 3 // Last chance before giving up
)

// StallDetector tracks tool call patterns to detect when an agent is stuck.
type StallDetector struct {
	// Configuration
	spinningThreshold   int // Number of identical calls before spinning detected
	noProgressThreshold int // Iterations without progress before detected

	// Tracking state
	callHistory      []string          // Hashes of recent tool calls
	lastCallHash     string            // Hash of the most recent call
	consecutiveSame  int               // Count of consecutive identical calls
	iterationsSince  int               // Iterations since last productive action
	filesRead        map[string]bool   // Files that have been read
	filesWritten     map[string]bool   // Files that have been written/edited
	stallCount       int               // Number of times stall was detected
	lastStallType    StallType         // Type of last detected stall
}

// NewStallDetector creates a detector with default thresholds.
func NewStallDetector() *StallDetector {
	return &StallDetector{
		spinningThreshold:   3,
		noProgressThreshold: 5,
		callHistory:         make([]string, 0, 20),
		filesRead:           make(map[string]bool),
		filesWritten:        make(map[string]bool),
	}
}

// NewStallDetectorWithConfig creates a detector with custom thresholds.
func NewStallDetectorWithConfig(spinningThreshold, noProgressThreshold int) *StallDetector {
	if spinningThreshold < 2 {
		spinningThreshold = 3
	}
	if noProgressThreshold < 2 {
		noProgressThreshold = 5
	}
	return &StallDetector{
		spinningThreshold:   spinningThreshold,
		noProgressThreshold: noProgressThreshold,
		callHistory:         make([]string, 0, 20),
		filesRead:           make(map[string]bool),
		filesWritten:        make(map[string]bool),
	}
}

// RecordToolCall records a tool call and checks for stall patterns.
// Returns the type of stall detected, if any.
func (sd *StallDetector) RecordToolCall(tc ports.LLMToolCall) StallType {
	hash := sd.hashToolCall(tc)

	// Track consecutive identical calls (spinning detection).
	if hash == sd.lastCallHash {
		sd.consecutiveSame++
	} else {
		sd.consecutiveSame = 1
		sd.lastCallHash = hash
	}

	// Add to history (keep last 20).
	sd.callHistory = append(sd.callHistory, hash)
	if len(sd.callHistory) > 20 {
		sd.callHistory = sd.callHistory[1:]
	}

	// Check for spinning.
	if sd.consecutiveSame >= sd.spinningThreshold {
		sd.recordStall(StallSpinning)
		return StallSpinning
	}

	// Track productive actions.
	isProductive := sd.isProductiveCall(tc)
	if isProductive {
		sd.iterationsSince = 0
		// Progress resets stall count.
		sd.stallCount = 0
	} else {
		sd.iterationsSince++
	}

	// Check for no progress.
	if sd.iterationsSince >= sd.noProgressThreshold {
		sd.recordStall(StallNoProgress)
		return StallNoProgress
	}

	return StallNone
}

func (sd *StallDetector) recordStall(t StallType) {
	sd.stallCount++
	sd.lastStallType = t
}

// GetRecoveryLevel returns how aggressively to recover based on stall count.
func (sd *StallDetector) GetRecoveryLevel() RecoveryLevel {
	switch {
	case sd.stallCount >= 3:
		return RecoveryFinal
	case sd.stallCount >= 2:
		return RecoveryInsistent
	default:
		return RecoveryNudge
	}
}

// ShouldAbort returns true if recovery attempts have been exhausted.
func (sd *StallDetector) ShouldAbort() bool {
	return sd.stallCount > 3
}

// RecordIteration marks the end of an iteration without tool calls.
func (sd *StallDetector) RecordIteration() StallType {
	sd.iterationsSince++
	if sd.iterationsSince >= sd.noProgressThreshold {
		return StallNoProgress
	}
	return StallNone
}

// Reset clears the detector state for a new run.
func (sd *StallDetector) Reset() {
	sd.callHistory = make([]string, 0, 20)
	sd.lastCallHash = ""
	sd.consecutiveSame = 0
	sd.iterationsSince = 0
	sd.filesRead = make(map[string]bool)
	sd.filesWritten = make(map[string]bool)
}

// GetStats returns current detector statistics.
func (sd *StallDetector) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"consecutive_same":       sd.consecutiveSame,
		"iterations_no_progress": sd.iterationsSince,
		"files_read":             len(sd.filesRead),
		"files_written":          len(sd.filesWritten),
		"stall_count":            sd.stallCount,
	}
}

// hashToolCall creates a hash of the tool name and arguments.
func (sd *StallDetector) hashToolCall(tc ports.LLMToolCall) string {
	data := tc.Name + ":" + string(tc.Arguments)
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:8]) // First 8 bytes is enough.
}

// isProductiveCall determines if a tool call represents progress.
func (sd *StallDetector) isProductiveCall(tc ports.LLMToolCall) bool {
	// Extract path from arguments if present.
	var args map[string]interface{}
	_ = json.Unmarshal(tc.Arguments, &args)

	path := ""
	if p, ok := args["path"].(string); ok {
		path = p
	} else if p, ok := args["file"].(string); ok {
		path = p
	}

	switch tc.Name {
	case "read_file", "list_dir", "search_code", "glob_search":
		// Reading a NEW file is productive.
		if path != "" && !sd.filesRead[path] {
			sd.filesRead[path] = true
			return true
		}
		return false

	case "write_file", "edit_file", "patch_file":
		// Any write is productive (files can be edited multiple times).
		if path != "" {
			sd.filesWritten[path] = true
		}
		return true

	case "shell_exec", "run_command":
		// Commands are productive (running tests, builds, etc).
		return true

	case "git_commit", "git_add", "git_diff":
		// Git operations are productive.
		return true

	default:
		// Unknown tools are considered productive to avoid false positives.
		return true
	}
}
