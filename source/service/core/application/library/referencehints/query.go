package referencehints

import (
	"sort"
	"strings"
	"unicode"
)

type QueryKind string

const (
	QueryText      QueryKind = "text"
	QueryComponent QueryKind = "component"
	QueryLabel     QueryKind = "label"
)

type Query struct {
	Kind  QueryKind
	Value string
}

const (
	segmentMin = 30
	segmentMax = 60
)

func Queries(ref Ref) []Query {
	content := collapse(ref.Content)
	queries := make([]Query, 0, 7)
	if len([]rune(content)) > segmentMax {
		for _, segment := range distinctiveSegments(content) {
			queries = append(queries, Query{Kind: QueryText, Value: segment})
		}
	} else if content != "" {
		queries = append(queries, Query{Kind: QueryText, Value: content})
	}

	component := strings.TrimSpace(ref.Component)
	if identifier(component) {
		for _, prefix := range []string{"function ", "const ", "class "} {
			queries = append(queries, Query{Kind: QueryComponent, Value: prefix + component})
		}
		queries = append(queries, Query{Kind: QueryComponent, Value: component + " ="})
	}

	label := collapse(ref.Label)
	if label != "" && !strings.EqualFold(label, content) {
		queries = append(queries, Query{Kind: QueryLabel, Value: label})
	}
	return queries
}

func collapse(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func identifier(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		if i == 0 && !(unicode.IsLetter(r) || r == '_' || r == '$') {
			return false
		}
		if i > 0 && !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$') {
			return false
		}
	}
	return true
}

type scoredSegment struct {
	value string
	score int
	start int
}

func distinctiveSegments(value string) []string {
	words := strings.Fields(value)
	if len(words) == 0 {
		return nil
	}
	var candidates []scoredSegment
	for start := range words {
		var selected []string
		length := 0
		for end := start; end < len(words); end++ {
			next := len([]rune(words[end]))
			if len(selected) > 0 {
				next++
			}
			if length+next > segmentMax {
				break
			}
			selected = append(selected, words[end])
			length += next
			if length >= segmentMin {
				candidate := strings.Join(selected, " ")
				candidates = append(candidates, scoredSegment{
					value: candidate,
					score: segmentScore(candidate),
					start: start,
				})
			}
		}
	}
	if len(candidates) == 0 {
		runes := []rune(value)
		if len(runes) > segmentMax {
			runes = runes[:segmentMax]
		}
		return []string{string(runes)}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if len([]rune(candidates[i].value)) != len([]rune(candidates[j].value)) {
			return len([]rune(candidates[i].value)) > len([]rune(candidates[j].value))
		}
		return candidates[i].start < candidates[j].start
	})
	out := []string{candidates[0].value}
	for _, candidate := range candidates[1:] {
		if len(out) == 2 {
			break
		}
		if !strings.Contains(strings.ToLower(out[0]), strings.ToLower(candidate.value)) &&
			!strings.Contains(strings.ToLower(candidate.value), strings.ToLower(out[0])) {
			out = append(out, candidate.value)
		}
	}
	return out
}

func segmentScore(value string) int {
	seen := make(map[string]struct{})
	score := 0
	for _, word := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len([]rune(word)) < 3 {
			continue
		}
		if _, ok := seen[word]; ok {
			continue
		}
		seen[word] = struct{}{}
		score += len([]rune(word))
	}
	return score
}
