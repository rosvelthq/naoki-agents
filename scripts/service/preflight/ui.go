package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	label      = "service-preflight"
	bannerIcon = "☰"
)

const categoryWidth = 12

var currentSection string

func logBanner(minimal bool) {
	if minimal {
		writeBookend("start (minimal)")
		return
	}
	writeBookend("start")
}

func logDone() {
	writeBookend("succeeded")
}

func writeBookend(word string) {
	if colorEnabled() {
		fmt.Fprintf(os.Stderr, "%s %s %s\n",
			paint(ansiDim, bannerIcon),
			paint(ansiCyan, label),
			paint(ansiDim, word))
		return
	}
	fmt.Fprintf(os.Stderr, "%s %s %s\n", bannerIcon, label, word)
}

// logSection sets the category for following logPass/logNote lines (no output).
func logSection(section string) {
	currentSection = section
}

func logPass(detail string) {
	writeStep(stepOK, detail, true)
}

func logNote(format string, args ...any) {
	writeStep(stepInfo, fmt.Sprintf(format, args...), true)
}

func logProgressEphemeral(detail string) {
	progressLineOpen = stderrIsTTY()
	if progressLineOpen {
		writeStep(stepProgress, detail, false)
		return
	}
	writeStep(stepProgress, detail, true)
}

func writeProgressLine(detail string) {
	writeStep(stepProgress, detail, false)
}

func writeStep(kind stepKind, detail string, newline bool) {
	mark, markPlain := stepMark(kind)
	cat := categorySlug()
	detail = strings.TrimSpace(detail)
	if colorEnabled() {
		fmt.Fprintf(os.Stderr, "%s %s %s", mark, paintCategory(cat), detail)
	} else {
		fmt.Fprintf(os.Stderr, "%s %-*s %s", markPlain, categoryWidth, cat, detail)
	}
	if newline {
		fmt.Fprintln(os.Stderr)
	}
}

func paintCategory(cat string) string {
	return paint(ansiCyan, fmt.Sprintf("%-*s", categoryWidth, cat))
}

func categorySlug() string {
	switch currentSection {
	case "Environment":
		return "environment"
	case "Docker Engine":
		return "docker"
	case "Supabase":
		return "supabase"
	case "Docker Compose":
		return "compose"
	case "Local Dev":
		return "local-dev"
	default:
		if currentSection == "" {
			return "local-dev"
		}
		s := strings.ToLower(currentSection)
		return strings.ReplaceAll(s, " ", "-")
	}
}

type stepKind int

const (
	stepOK stepKind = iota
	stepInfo
	stepFail
	stepProgress
)

func stepMark(kind stepKind) (colored, plain string) {
	switch kind {
	case stepOK:
		return paint(ansiGreen, "✓"), "✓"
	case stepInfo:
		return paint(ansiDim, "·"), "·"
	case stepProgress:
		return paint(ansiYellow, "→"), "→"
	case stepFail:
		return paint(ansiRed, "✗"), "✗"
	default:
		return "?", "?"
	}
}

func logFail(err error) {
	var reg *insecureRegistryError
	if errors.As(err, &reg) {
		currentSection = "Docker Engine"
		writeStep(stepFail, highlightErr(reg.msg), true)
		fmt.Fprint(os.Stderr, dockerEngineRegistryExample(reg.host))
		fmt.Fprintln(os.Stderr)
		return
	}
	if currentSection == "" {
		currentSection = "Local Dev"
	}
	writeStep(stepFail, highlightErr(err.Error()), true)
	fmt.Fprintln(os.Stderr)
}
