package main

import (
	"fmt"
	"os"
	"strings"
)

const label = "service-down"

const categoryWidth = 12

var currentSection string

func logBanner() {
	fmt.Fprintf(os.Stderr, "%s %s\n", paint(ansiCyan, label), bannerShutdown())
}

func bannerShutdown() string {
	if colorEnabled() {
		return paint(ansiDim, "▼") + " " + paint(ansiDim, "shutdown")
	}
	return "▼ shutdown"
}

func logSection(section string) {
	currentSection = section
}

func logPass(detail string) {
	writeStep(stepOK, detail, true)
}

func logDone() {
	currentSection = "Local Dev"
	writeStep(stepOK, "stopped", true)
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
	case "Docker Compose":
		return "compose"
	case "Supabase":
		return "supabase"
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
	if currentSection == "" {
		currentSection = "Local Dev"
	}
	writeStep(stepFail, highlightErr(err.Error()), true)
	fmt.Fprintln(os.Stderr)
}
