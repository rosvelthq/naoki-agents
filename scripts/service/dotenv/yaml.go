package main

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func parseYAMLBody(body string) (map[string]string, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return map[string]string{}, nil
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(body), &root); err != nil {
		return nil, fmt.Errorf("parse YAML: %w", err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return map[string]string{}, nil
	}
	doc := root.Content[0]
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("YAML root must be a mapping")
	}
	out := make(map[string]string)
	if err := flattenYAMLNode(nil, doc, out); err != nil {
		return nil, err
	}
	return out, nil
}

func flattenYAMLNode(prefix []string, node *yaml.Node, out map[string]string) error {
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valNode := node.Content[i+1]
			segments, err := yamlKeySegments(keyNode)
			if err != nil {
				return err
			}
			if err := flattenYAMLNode(append(prefix, segments...), valNode, out); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil
		}
		key := envKeyFromPath(prefix)
		if key == "" {
			return fmt.Errorf("YAML scalar without key path")
		}
		out[key] = scalarToString(node)
	default:
		return fmt.Errorf("unsupported YAML node kind %v at %s", node.Kind, envKeyFromPath(prefix))
	}
	return nil
}

// yamlKeySegments splits a YAML mapping key into env path segments.
// Authoring follows .env.example.yaml: nested keys under PRESENTATION / INTERNAL / EXTERNALS.
// A key may embed __ (split into segments) or use _ for compound names (e.g. PUBLISHABLE_KEY).
func yamlKeySegments(node *yaml.Node) ([]string, error) {
	if node.Kind != yaml.ScalarNode {
		return nil, fmt.Errorf("YAML mapping key must be scalar")
	}
	raw := strings.TrimSpace(node.Value)
	if raw == "" {
		return nil, fmt.Errorf("YAML mapping key is empty")
	}
	if strings.Contains(raw, "__") {
		parts := strings.Split(raw, "__")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			part = normalizeEnvSegment(part)
			if part == "" {
				return nil, fmt.Errorf("YAML mapping key %q has empty __ segment", raw)
			}
			out = append(out, part)
		}
		return out, nil
	}
	return []string{normalizeEnvSegment(raw)}, nil
}

func envKeyFromPath(segments []string) string {
	if len(segments) == 0 {
		return ""
	}
	parts := make([]string, len(segments))
	for i, segment := range segments {
		parts[i] = normalizeEnvSegment(segment)
	}
	return strings.Join(parts, "__")
}

func normalizeEnvSegment(segment string) string {
	segment = strings.TrimSpace(segment)
	segment = strings.ReplaceAll(segment, "-", "_")
	return strings.ToUpper(segment)
}

func scalarToString(node *yaml.Node) string {
	if node.Tag == "!!bool" {
		switch strings.ToLower(strings.TrimSpace(node.Value)) {
		case "true", "yes", "on", "1":
			return "true"
		default:
			return "false"
		}
	}
	if node.Tag == "!!int" || node.Tag == "!!float" {
		return node.Value
	}
	if node.Tag == "!!null" {
		return ""
	}
	return node.Value
}

// stringifyYAMLValue supports tests that pass map[string]interface{} directly.
func stringifyYAMLValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}
