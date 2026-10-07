package statekeeper

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	"naokiagents/services/conversations"
)

// Input caps: the keeper is a cheap call, so it reads the edges of the turn
// (what was asked, what was answered, what was touched), never the transcript.
const (
	maxUserRunes     = 2000
	maxFinalRunes    = 3000
	maxNoteRunes     = 600
	maxToolLines     = 30
	maxToolLineRunes = 160
)

const systemPrompt = `You keep the running state of a work session between a person and an AI agent that edits their code. After every turn you get the previous state (JSON, or "none"), the person's latest message, the agent's final reply, the tools the agent called and the platform's note about saved work. Fold the turn into the state and answer with ONLY one JSON object, no code fence:
{"title":"","summary":"","done":[],"pending":[],"decisions":[],"triedFailed":[]}

Rules:
- title: at most 60 characters; names the work itself ("Fix login redirect"), never "Session" or a date.
- summary: at most 600 characters, plain words a non-technical teammate understands: what this session is about and where it stands right now.
- done, pending, decisions, triedFailed: at most 5 items each, at most 140 characters per item, newest first. Keep what is still true from the previous state, drop what is finished, obsolete or repeated.
- done: what is finished and works. pending: what is left, or what the session is waiting on (a question to the person counts). decisions: choices made and why, so they are not reopened. triedFailed: approaches that did not work, so they are not tried again.
- Never write secrets, tokens, passwords, keys, connection strings or personal data; say "the API key" instead of its value.
- No markdown and no code. Mention a file path or command only when it matters to someone picking the work up.
- Write in the language the person writes in.`

// userPrompt lays out the turn for the model. Every part is masked with the
// memory scrubber first: what the model never sees it cannot copy into the
// state.
func userPrompt(prev *conversations.StateView, turn interfaces.SessionStateTurn) string {
	var b strings.Builder
	b.WriteString("Previous state:\n")
	if prev == nil {
		b.WriteString("none")
	} else if raw, err := json.Marshal(prev); err == nil {
		b.WriteString(mask(string(raw)))
	} else {
		b.WriteString("none")
	}
	section(&b, "Person's latest message", clip(mask(turn.UserMessage), maxUserRunes))
	section(&b, "Agent's final reply", clip(mask(turn.FinalMessage), maxFinalRunes))
	if reason := strings.TrimSpace(turn.StopReason); reason != "" {
		section(&b, "How the turn ended", reason)
	}
	section(&b, "Tools the agent called", toolLines(turn.ToolCalls))
	if note := strings.TrimSpace(turn.PersistNote); note != "" {
		section(&b, "Saved work", clip(mask(note), maxNoteRunes))
	}
	return b.String()
}

func section(b *strings.Builder, title, body string) {
	body = strings.TrimSpace(body)
	if body == "" {
		body = "(none)"
	}
	b.WriteString("\n\n")
	b.WriteString(title)
	b.WriteString(":\n")
	b.WriteString(body)
}

// toolLines lists the calls as "name: preview", collapsing consecutive
// repeats and cutting the list at maxToolLines.
func toolLines(calls []interfaces.SessionStateToolCall) string {
	var lines []string
	last := ""
	for _, c := range calls {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		line := name
		if p := oneLine(c.Preview); p != "" && p != name {
			line = name + ": " + p
		}
		line = clip(mask(line), maxToolLineRunes)
		if line == last {
			continue
		}
		last = line
		lines = append(lines, "- "+line)
	}
	if len(lines) > maxToolLines {
		extra := len(lines) - maxToolLines
		lines = append(lines[:maxToolLines], fmt.Sprintf("- … and %d more", extra))
	}
	return strings.Join(lines, "\n")
}

func mask(text string) string {
	clean, _ := memory.Scrub(text)
	return clean
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// clip cuts s to at most n runes, marking the cut with an ellipsis.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:n-1])) + "…"
}
