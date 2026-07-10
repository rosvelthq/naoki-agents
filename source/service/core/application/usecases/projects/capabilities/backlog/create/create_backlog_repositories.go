package create

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/backlog"
)

func normalizePlannedRepositories(appName, appDescription string, defaultProductType backlog.ProductType, in []PlannedRepository) []PlannedRepository {
	if len(in) == 0 {
		return []PlannedRepository{{
			Name:         strings.TrimSpace(appName),
			Role:         "full product",
			Description:  strings.TrimSpace(appDescription),
			ProductType:  string(defaultProductType),
			TemplateHint: string(defaultProductType),
		}}
	}

	seen := make(map[string]int)
	out := make([]PlannedRepository, 0, len(in))
	for i, repo := range in {
		name := strings.TrimSpace(repo.Name)
		role := strings.TrimSpace(repo.Role)
		description := strings.TrimSpace(repo.Description)
		productType := strings.TrimSpace(repo.ProductType)
		templateHint := strings.TrimSpace(repo.TemplateHint)

		if name == "" {
			if role != "" {
				name = fmt.Sprintf("%s %s", appName, role)
			} else {
				name = fmt.Sprintf("%s repo %d", appName, i+1)
			}
		}
		if description == "" {
			description = appDescription
		}
		if templateHint == "" {
			templateHint = strings.Join([]string{name, role, productType}, " ")
		}

		key := strings.ToLower(name)
		seen[key]++
		if seen[key] > 1 {
			name = fmt.Sprintf("%s %d", name, seen[key])
		}

		out = append(out, PlannedRepository{
			Name:         name,
			Role:         role,
			Description:  description,
			ProductType:  productType,
			TemplateHint: templateHint,
		})
	}
	return out
}

func repositoryProductType(repo PlannedRepository, fallback backlog.ProductType) backlog.ProductType {
	if pt := parseBacklogProductType(repo.ProductType); pt != "" {
		return pt
	}
	text := strings.ToLower(strings.Join([]string{repo.Name, repo.Role, repo.Description, repo.TemplateHint}, " "))
	switch {
	case containsAny(text, "mobile", "ios", "android", "expo", "react native"):
		return backlog.ProductTypeMobile
	case containsAny(text, "api", "backend", "server", "express", "laravel", "php", "node", "service"):
		return backlog.ProductTypeAPI
	case containsAny(text, "frontend", "front-end", "client", "web", "ui", "interface", "next", "react"):
		return backlog.ProductTypeWeb
	case fallback != "":
		return fallback
	default:
		return backlog.ProductTypeWeb
	}
}

func parseBacklogProductType(s string) backlog.ProductType {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(backlog.ProductTypeWeb):
		return backlog.ProductTypeWeb
	case string(backlog.ProductTypeMobile):
		return backlog.ProductTypeMobile
	case string(backlog.ProductTypeIOS):
		return backlog.ProductTypeIOS
	case string(backlog.ProductTypeAndroid):
		return backlog.ProductTypeAndroid
	case string(backlog.ProductTypeAPI):
		return backlog.ProductTypeAPI
	case string(backlog.ProductTypeFullstack):
		return backlog.ProductTypeFullstack
	case string(backlog.ProductTypeDesktop):
		return backlog.ProductTypeDesktop
	default:
		return ""
	}
}

func containsAny(s string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
