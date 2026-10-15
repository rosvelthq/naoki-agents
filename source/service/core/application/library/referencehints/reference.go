package referencehints

import (
	"encoding/json"
	"strings"
)

const tokenOpen = "⟦ctx "
const tokenClose = "⟧"

type Ref struct {
	Label         string     `json:"label"`
	Selector      string     `json:"selector"`
	Note          string     `json:"note"`
	Content       string     `json:"content"`
	Component     string     `json:"component"`
	Ancestors     []Ancestor `json:"ancestors"`
	AncestorChain string     `json:"ancestorChain"`
	Route         string     `json:"route"`
	Endpoint      string     `json:"endpoint"`
}

type Ancestor struct {
	Tag       string `json:"tag"`
	ID        string `json:"id"`
	Class     string `json:"cls"`
	Component string `json:"component"`
}

func Parse(text string) []Ref {
	var refs []Ref
	for offset := 0; offset < len(text); {
		rel := strings.Index(text[offset:], tokenOpen)
		if rel < 0 {
			break
		}
		start := offset + rel
		jsonStart := start + len(tokenOpen)
		jsonEnd, ok := objectEnd(text, jsonStart)
		if !ok || !strings.HasPrefix(text[jsonEnd:], tokenClose) {
			offset = jsonStart
			continue
		}

		var ref Ref
		if err := json.Unmarshal([]byte(text[jsonStart:jsonEnd]), &ref); err == nil {
			refs = append(refs, ref)
			refs = append(refs, Parse(ref.Note)...)
		}
		offset = jsonEnd + len(tokenClose)
	}
	return refs
}

func objectEnd(text string, start int) (int, bool) {
	if start >= len(text) || text[start] != '{' {
		return 0, false
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1, true
			}
			if depth < 0 {
				return 0, false
			}
		}
	}
	return 0, false
}
