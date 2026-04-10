package hatsu2

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"naokiagents/core/ports"
)

// StallType indicates the kind of stall detected.
type StallType int

const (
	StallNone       StallType = iota
	StallSpinning             // same tool call repeated StallThreshold times
	StallNoProgress           // no meaningful output change for NoProgressThreshold iterations
)

// stallDetector tracks tool call patterns to detect when the agent is stuck.
type stallDetector struct {
	spinThreshold   int
	noProgMax       int
	lastHash        string
	consecutiveSame int
	noProgCount     int
	stallCount      int
	filesRead       map[string]bool
	filesWritten    map[string]bool
}

func newStallDetector(spinThreshold, noProgressMax int) *stallDetector {
	if spinThreshold < 2 {
		spinThreshold = 3
	}
	if noProgressMax < 2 {
		noProgressMax = 5
	}
	return &stallDetector{
		spinThreshold: spinThreshold,
		noProgMax:     noProgressMax,
		filesRead:     make(map[string]bool),
		filesWritten:  make(map[string]bool),
	}
}

// Record records tool calls from a batch and returns a stall type if detected.
func (sd *stallDetector) Record(calls []ports.LLMToolCall) StallType {
	for _, tc := range calls {
		if st := sd.recordOne(tc); st != StallNone {
			return st
		}
	}
	return StallNone
}

func (sd *stallDetector) recordOne(tc ports.LLMToolCall) StallType {
	h := hashCall(tc)

	if h == sd.lastHash {
		sd.consecutiveSame++
	} else {
		sd.consecutiveSame = 1
		sd.lastHash = h
	}

	if sd.consecutiveSame >= sd.spinThreshold {
		sd.stallCount++
		return StallSpinning
	}

	if sd.isProductive(tc) {
		sd.noProgCount = 0
		sd.stallCount = 0
	} else {
		sd.noProgCount++
	}

	if sd.noProgCount >= sd.noProgMax {
		sd.stallCount++
		return StallNoProgress
	}

	return StallNone
}

// ShouldAbort returns true when recovery attempts have been exhausted.
func (sd *stallDetector) ShouldAbort() bool {
	return sd.stallCount > 3
}

// NudgeMessage returns an escalating recovery message.
func (sd *stallDetector) NudgeMessage() string {
	switch {
	case sd.stallCount >= 3:
		return "You have been stuck for a while. You MUST call 'done' or 'return_to_author' immediately."
	case sd.stallCount >= 2:
		return fmt.Sprintf("You have repeated this action %d times. You MUST try a different strategy or call 'done' / 'return_to_author'.", sd.consecutiveSame)
	default:
		return "You seem to be repeating the same action. Consider a different approach."
	}
}

func (sd *stallDetector) isProductive(tc ports.LLMToolCall) bool {
	var args map[string]any
	_ = json.Unmarshal(tc.Arguments, &args)

	path, _ := args["path"].(string)
	if path == "" {
		path, _ = args["file"].(string)
	}

	switch tc.Name {
	case "read_file", "list_dir", "search_files", "find_files":
		if path != "" && !sd.filesRead[path] {
			sd.filesRead[path] = true
			return true
		}
		return false
	case "write_file", "edit_file":
		if path != "" {
			sd.filesWritten[path] = true
		}
		return true
	case "shell_exec", "git_commit", "git_diff":
		return true
	default:
		return true
	}
}

func hashCall(tc ports.LLMToolCall) string {
	data := tc.Name + ":" + string(tc.Arguments)
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:8])
}
