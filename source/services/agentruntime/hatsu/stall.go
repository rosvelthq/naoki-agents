package hatsu

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"naokiagents/platform/llm"
)

// stallType classifies a stall verdict for the loop.
type stallType int

const (
	stallNone       stallType = iota
	stallSpinning             // same tool call repeated spinThreshold times
	stallNoProgress           // no productive call for noProgMax iterations
)

// stallDetector tracks tool-call patterns to detect when the agent is stuck.
// Verbatim port of legacy/.../stall.go with ports renamed.
type stallDetector struct {
	spinThreshold      int
	noProgMax          int
	lastHash           string
	consecutiveSame    int
	noProgCount        int
	stallCount         int
	filesRead          map[string]bool
	productiveTools    map[string]struct{}
	productivePathArgs []string
}

func newStallDetector(spinThreshold, noProgressMax int, productiveTools, productivePathArgs []string) *stallDetector {
	if spinThreshold < 2 {
		spinThreshold = 3
	}
	if noProgressMax < 2 {
		noProgressMax = 5
	}
	tools := make(map[string]struct{}, len(productiveTools))
	for _, name := range productiveTools {
		tools[name] = struct{}{}
	}
	return &stallDetector{
		spinThreshold:      spinThreshold,
		noProgMax:          noProgressMax,
		filesRead:          make(map[string]bool),
		productiveTools:    tools,
		productivePathArgs: productivePathArgs,
	}
}

// Record observes a batch of tool calls and returns a stall verdict if
// any single call triggers one.
func (sd *stallDetector) Record(calls []llm.ToolCall) stallType {
	for _, tc := range calls {
		if st := sd.recordOne(tc); st != stallNone {
			return st
		}
	}
	return stallNone
}

func (sd *stallDetector) recordOne(tc llm.ToolCall) stallType {
	h := hashCall(tc)
	if h == sd.lastHash {
		sd.consecutiveSame++
	} else {
		sd.consecutiveSame = 1
		sd.lastHash = h
	}
	if sd.consecutiveSame >= sd.spinThreshold {
		sd.stallCount++
		return stallSpinning
	}
	if sd.isProductive(tc) {
		sd.noProgCount = 0
		sd.stallCount = 0
	} else {
		sd.noProgCount++
	}
	if sd.noProgCount >= sd.noProgMax {
		sd.stallCount++
		return stallNoProgress
	}
	return stallNone
}

// ShouldAbort reports whether the loop should give up after repeated
// stall events.
func (sd *stallDetector) ShouldAbort() bool { return sd.stallCount > 3 }

// NudgeMessage returns escalating nudge text the loop appends as a
// user turn to push the agent toward finishing or trying something else.
func (sd *stallDetector) NudgeMessage() string {
	switch {
	case sd.stallCount >= 3:
		return "You appear to be in a loop. Consider finishing with what you have or trying a different approach."
	case sd.stallCount >= 2:
		return fmt.Sprintf("This action has been repeated %d times. A different strategy might help.",
			sd.consecutiveSame)
	default:
		return "You seem to be repeating the same action. Consider a different approach."
	}
}

func (sd *stallDetector) isProductive(tc llm.ToolCall) bool {
	var args map[string]any
	_ = json.Unmarshal(tc.Arguments, &args)
	path := ""
	for _, key := range sd.productivePathArgs {
		if value, _ := args[key].(string); value != "" {
			path = value
			break
		}
	}
	if _, ok := sd.productiveTools[tc.Name]; ok {
		if path != "" && !sd.filesRead[path] {
			sd.filesRead[path] = true
			return true
		}
		return path == "" // listing without a path counts as productive once
	}
	return true
}

func hashCall(tc llm.ToolCall) string {
	data := tc.Name + ":" + string(tc.Arguments)
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:8])
}
