// Package lesson assembles, without a model, the note an environment run leaves
// behind: how the repository ran, or what did not work.
package lesson

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/domain/naokifile"
)

const (
	TitleRuns      = "How this repository runs"
	TitleDidNotRun = "What did not work here"

	maxFixed    = 3
	maxFailures = 5
	maxLine     = 220
)

// Note is the text of a lesson, before it is scrubbed and stored.
type Note struct {
	Title string
	Body  string
}

// Success describes a repository that ran: the final NAOKIFILE plus the
// failures the loop went through to get there, most recent first.
func Success(nf naokifile.Naokifile, failures []string) Note {
	var b builder
	b.line("BASE: " + oneLine(nf.Image.Base))
	if len(nf.Image.Ports) > 0 {
		b.line("PORTS: " + oneLine(strings.Join(nf.Image.Ports, ", ")))
	}
	b.section("IMAGE.BUILD", naokifile.RunsSequential(nf.Image.Build))
	b.section("SETUP", naokifile.RunsSequential(nf.Workflows.Scripts[naokifile.SetupScriptName]))
	b.section("RUN", naokifile.RunsSequential(nf.Workflows.Scripts[naokifile.RunScriptName]))
	b.fixed(failures, maxFixed, "Fixed along the way:")
	return Note{Title: TitleRuns, Body: b.String()}
}

// Failure describes a run that gave up, with its most recent failures first.
func Failure(failures []string) Note {
	var b builder
	b.fixed(failures, maxFailures, "Attempts that failed:")
	if b.String() == "" {
		b.line("The run ended without a working NAOKIFILE.")
	}
	return Note{Title: TitleDidNotRun, Body: b.String()}
}

// Anchor identifies the NAOKIFILE a lesson was true for.
func Anchor(canonical []byte) string {
	if len(canonical) == 0 {
		return ""
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// builder keeps the body inside memory.BodyMax: lines are added in priority
// order and the ones that no longer fit are dropped, never cut mid-line.
type builder struct {
	sb   strings.Builder
	full bool
}

func (b *builder) String() string { return strings.TrimRight(b.sb.String(), "\n") }

func (b *builder) line(s string) {
	if b.full || s == "" {
		return
	}
	s = clip(s, maxLine)
	if len([]rune(b.sb.String()))+len([]rune(s))+1 > memory.BodyMax {
		b.full = true
		return
	}
	b.sb.WriteString(s + "\n")
}

func (b *builder) section(name string, commands []string) {
	if len(commands) == 0 {
		return
	}
	b.line(name + ":")
	for _, c := range commands {
		b.line("- " + oneLine(c))
	}
}

func (b *builder) fixed(failures []string, max int, heading string) {
	n := 0
	var lines []string
	for _, f := range failures {
		f = oneLine(f)
		if f == "" {
			continue
		}
		lines = append(lines, "- "+f)
		if n++; n == max {
			break
		}
	}
	if len(lines) == 0 {
		return
	}
	b.line(heading)
	for _, l := range lines {
		b.line(l)
	}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func clip(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
