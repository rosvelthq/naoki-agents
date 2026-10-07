// Package repoprofile names the parts of a repository profile: the notes an
// indexing run leaves so later agents open the one they need instead of
// exploring. The catalogue is generic on purpose; nothing here knows a stack.
package repoprofile

import (
	"strings"
	"time"
)

const (
	// TagPrefix marks a profile section; the rest of the tag is the section key.
	TagPrefix = "profile:"
	// OverviewKey is the tool argument that becomes the repository map.
	OverviewKey = "overview"
	// OverviewMax and SectionMax are in characters, like the map's own cap.
	OverviewMax = 2000
	SectionMax  = 1500
	// MaxAge is how long a profile stays current once the repository moved on.
	MaxAge = 14 * 24 * time.Hour
)

// Section is one profile note: Key is the tool argument and the tag suffix,
// Title the note's exact title, Hint what belongs in it.
type Section struct {
	Key   string
	Title string
	Hint  string
}

// Sections in the order they are shown and asked for.
var Sections = []Section{
	{Key: "conventions", Title: "Conventions",
		Hint: "folder structure, naming, code style, how tests are organised, lint/format tools, commit conventions"},
	{Key: "design_colors", Title: "Design & colors",
		Hint: "where design tokens, theme, colors and fonts are defined; the main values; components with hard-coded colors"},
	{Key: "important_logic", Title: "Where the important logic lives",
		Hint: "entry points, routes/API, domain logic, data and models, state"},
	{Key: "assets", Title: "Assets",
		Hint: "images, icons, fonts and static files, and how the code references them"},
	{Key: "run_test_verify", Title: "Run, test, verify",
		Hint: "the real commands to install, run, test, lint, type-check and build; which check is quick and which is slow"},
}

// ByTitle finds a section by its exact note title.
func ByTitle(title string) (Section, bool) {
	for _, s := range Sections {
		if s.Title == title {
			return s, true
		}
	}
	return Section{}, false
}

// ByKey finds a section by its tool argument.
func ByKey(key string) (Section, bool) {
	for _, s := range Sections {
		if s.Key == key {
			return s, true
		}
	}
	return Section{}, false
}

// Tag is the tag a section's note carries.
func (s Section) Tag() string { return TagPrefix + s.Key }

// IsProfile reports whether tags mark a profile section.
func IsProfile(tags []string) bool {
	for _, t := range tags {
		if strings.HasPrefix(t, TagPrefix) {
			return true
		}
	}
	return false
}

// Stale decides whether a profile written at anchor on createdAt needs to be
// written again: the repository moved (head differs) and the profile is older
// than MaxAge. An empty head means it is not known yet, and only age counts;
// the caller asks again once it has the head.
func Stale(anchor, head string, createdAt, now time.Time) bool {
	if !createdAt.Before(now.Add(-MaxAge)) {
		return false
	}
	return head == "" || anchor != head
}
