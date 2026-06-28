package create

import (
	"context"
	"sort"
	"strings"

	"naokiagents/service/core/domain/template"
)

func (uc *UseCase) resolveTemplate(ctx context.Context, cmd Command) (*template.Template, error) {
	if uc.templates == nil {
		return nil, nil
	}
	rows, _, err := uc.templates.ListLatest(ctx, nil, 0, 100)
	if err != nil {
		return nil, err
	}
	if best := bestTemplateMatch(rows, cmd); best != nil {
		return best, nil
	}
	if pkg := productTypeToPackageID(cmd.Backlog.ProductType); pkg != "" {
		return uc.templates.GetLatestByPackageID(ctx, pkg)
	}
	return nil, nil
}

func bestTemplateMatch(rows []template.Template, cmd Command) *template.Template {
	keywords := templateKeywords(cmd)
	if len(keywords) == 0 {
		return nil
	}
	var best *template.Template
	bestScore := 0
	for i := range rows {
		if score := scoreTemplate(rows[i], keywords); score > bestScore {
			bestScore = score
			best = &rows[i]
		}
	}
	return best
}

func scoreTemplate(t template.Template, keywords []string) int {
	stacks := strings.ToLower(flattenTemplateStacks(t.Stacks))
	text := strings.ToLower(t.Name + " " + t.Description)
	score := 0
	for _, k := range keywords {
		switch {
		case stacks != "" && strings.Contains(stacks, k):
			score += 3
		case strings.Contains(text, k):
			score++
		}
	}
	return score
}

func templateKeywords(cmd Command) []string {
	var raw []string
	raw = append(raw, string(cmd.Backlog.ProductType))
	for _, c := range cmd.Clarifications {
		raw = append(raw, c.Question, c.Answer)
	}
	for _, sec := range cmd.Backlog.Sections {
		for _, task := range sec.Children {
			raw = append(raw, task.Tech)
		}
	}

	seen := make(map[string]bool)
	var out []string
	for _, s := range raw {
		for _, tok := range tokenize(s) {
			if len(tok) < 2 || templateStopwords[tok] || seen[tok] {
				continue
			}
			seen[tok] = true
			out = append(out, tok)
		}
	}
	return out
}

func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && !(r >= 'A' && r <= 'Z')
	})
}

func flattenTemplateStacks(s template.Stacks) string {
	var parts []string
	for layer, kv := range s {
		for k, v := range kv {
			parts = append(parts, layer+":"+k+":"+v)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

var templateStopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "app": true,
	"application": true, "build": true, "want": true, "need": true, "should": true,
	"that": true, "this": true, "use": true, "using": true, "user": true,
	"users": true, "what": true, "which": true, "how": true, "are": true,
	"will": true, "from": true, "your": true, "you": true, "our": true,
	"product": true, "feature": true, "features": true, "platform": true,
	"platforms": true, "style": true, "design": true,
	"do": true, "to": true, "of": true, "in": true, "on": true, "or": true,
	"an": true, "is": true, "it": true, "we": true, "be": true, "by": true,
	"at": true, "as": true, "my": true, "no": true, "so": true,
}
