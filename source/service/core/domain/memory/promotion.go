package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ProposalKeyPrefix starts the source key of every platform proposal. A seed
// file whose frontmatter key has it keeps that key as its source key, so
// committing a proposal turns the proposed row itself ACTIVE.
const ProposalKeyPrefix = "proposed/"

// proposalKeyHexLen is how much of the tag-set hash a proposal key keeps.
const proposalKeyHexLen = 16

// PromotionEvidence is everything a proposal keeps about where it came from:
// counts, never organization or repository ids.
type PromotionEvidence struct {
	Orgs         int `json:"orgs"`
	Repositories int `json:"repositories"`
	Helpful      int `json:"helpful"`
}

// PromotionCandidate is a group of lessons that several organizations learned
// independently about repositories with the same tag set.
type PromotionCandidate struct {
	// Tags is the group's tag set, sorted and without duplicates.
	Tags     []string
	Evidence PromotionEvidence
	// Bodies are up to five lessons, most helpful first.
	Bodies []string
	// SourceNames are the source repositories' full names and the source
	// organizations' names and slugs. They exist for the leak check alone and
	// must never be stored or sent to a model.
	SourceNames []string
}

// PlatformProposal is a PROPOSED platform note with its evidence.
type PlatformProposal struct {
	Note     PlatformNote
	Evidence PromotionEvidence
}

// ProposalSourceKey names the proposal for a tag set: the same tags, in any
// order, always give the same key.
func ProposalSourceKey(tags []string) string {
	set := NormalizeTagSet(tags)
	sum := sha256.Sum256([]byte(strings.Join(set, "\x00")))
	return ProposalKeyPrefix + hex.EncodeToString(sum[:])[:proposalKeyHexLen]
}

// IsProposalKey reports whether key names a platform proposal.
func IsProposalKey(key string) bool {
	return strings.HasPrefix(key, ProposalKeyPrefix) && len(key) > len(ProposalKeyPrefix)
}

// NormalizeTagSet trims, drops empty and duplicate tags and sorts the rest.
func NormalizeTagSet(tags []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// minLeakNameLen keeps a two-letter owner or repository name from refusing
// every proposal that happens to contain that word.
const minLeakNameLen = 3

var (
	reLeakURL    = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://`)
	reLeakWWW    = regexp.MustCompile(`(?i)\bwww\.`)
	reLeakEmail  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z0-9.-]+`)
	reLeakDomain = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|net|org|io|dev|app|ai|co|cloud|sh|xyz|me|tech|site|online|info|biz)\b`)
	reLeakHome   = regexp.MustCompile(`(?i)(?:/Users/|[A-Z]:\\Users\\)`)
)

// SourceLeak returns why text cannot leave the organizations it was learned
// in, or "" when it can: a URL, a domain, an email address, a home directory,
// or one of names (repository full names and their owner/name parts,
// organization names and slugs), matched case-insensitively as whole words.
// A name equal to one of tags identifies nobody (a repository called after its
// stack) and is ignored.
func SourceLeak(text string, names, tags []string) string {
	for _, c := range []struct {
		re  *regexp.Regexp
		why string
	}{
		{reLeakURL, "a URL"}, {reLeakWWW, "a URL"}, {reLeakEmail, "an email address"},
		{reLeakDomain, "a domain"}, {reLeakHome, "a home directory"},
	} {
		if c.re.MatchString(text) {
			return c.why
		}
	}
	generic := map[string]bool{}
	for _, t := range tags {
		generic[strings.ToLower(strings.TrimSpace(t))] = true
	}
	lower := strings.ToLower(text)
	for _, name := range leakNames(names) {
		if generic[name] {
			continue
		}
		if containsWord(lower, name) {
			return "a source repository or organization name"
		}
	}
	return ""
}

// leakNames expands each name into itself and its slash-separated parts,
// lowercased, dropping the ones too short to mean anything.
func leakNames(names []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if utf8.RuneCountInString(s) < minLeakNameLen || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, n := range names {
		add(n)
		for _, part := range strings.Split(n, "/") {
			add(part)
		}
	}
	return out
}

// containsWord reports whether word occurs in text with no letter or digit
// right before or after it. Both are lowercase.
func containsWord(text, word string) bool {
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		if !wordRune(lastRune(text[:start])) && !wordRune(firstRune(text[end:])) {
			return true
		}
		from = start + 1
	}
	return false
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
