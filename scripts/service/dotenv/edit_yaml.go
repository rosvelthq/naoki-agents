package main

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

func applyYAMLUpdates(body string, updates map[string]string) (string, error) {
	body = strings.TrimRight(body, "\n") + "\n"
	if strings.TrimSpace(body) == "" {
		var root yaml.Node
		root.Kind = yaml.MappingNode
		root.Tag = "!!map"
		for _, k := range sortedKeys(updates) {
			if err := upsertYAMLPath(&root, pathSegments(k), updates[k]); err != nil {
				return "", err
			}
		}
		return encodeYAMLMapping(&root)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", fmt.Errorf("parse YAML: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return "", fmt.Errorf("YAML document is empty")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return "", fmt.Errorf("YAML root must be a mapping")
	}
	for _, k := range sortedKeys(updates) {
		if err := upsertYAMLPath(root, pathSegments(k), updates[k]); err != nil {
			return "", err
		}
	}
	return encodeYAMLDocument(&doc)
}

func encodeYAMLDocument(doc *yaml.Node) (string, error) {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return "", fmt.Errorf("invalid YAML document node")
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(4)
	// Encode the root mapping (keeps node comments); DocumentNode wrapping
	// can drop or duplicate document markers depending on yaml.v3 version.
	if err := enc.Encode(doc.Content[0]); err != nil {
		_ = enc.Close()
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func encodeYAMLMapping(root *yaml.Node) (string, error) {
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	return encodeYAMLDocument(doc)
}

func upsertYAMLPath(root *yaml.Node, segments []string, value string) error {
	if len(segments) == 0 {
		return fmt.Errorf("empty YAML path")
	}
	node := root
	for i, seg := range segments {
		if node.Kind != yaml.MappingNode {
			return fmt.Errorf("YAML path %q is not a mapping", strings.Join(segments[:i], "__"))
		}
		last := i == len(segments)-1
		idx := findYAMLMapKey(node, seg)
		if idx < 0 {
			keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: seg}
			var valNode *yaml.Node
			if last {
				valNode = scalarNodeForValue(value)
			} else {
				valNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			node.Content = append(node.Content, keyNode, valNode)
			if last {
				return nil
			}
			node = valNode
			continue
		}
		valNode := node.Content[idx+1]
		if last {
			keepHead := valNode.HeadComment
			keepLine := valNode.LineComment
			keepFoot := valNode.FootComment
			*valNode = *scalarNodeForValue(value)
			valNode.HeadComment = keepHead
			valNode.LineComment = keepLine
			valNode.FootComment = keepFoot
			return nil
		}
		if valNode.Kind != yaml.MappingNode {
			return fmt.Errorf("YAML path %q is not a mapping", strings.Join(segments[:i+1], "__"))
		}
		node = valNode
	}
	return nil
}

func findYAMLMapKey(m *yaml.Node, want string) int {
	want = normalizeEnvSegment(want)
	for i := 0; i < len(m.Content); i += 2 {
		keyNode := m.Content[i]
		segs, err := yamlKeySegments(keyNode)
		if err != nil || len(segs) != 1 {
			// Embedded __ in a single key: compare full env path segment join.
			if err == nil && normalizeLookupKey(keyNode.Value) == want {
				return i
			}
			continue
		}
		if segs[0] == want {
			return i
		}
	}
	return -1
}

func scalarNodeForValue(value string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	if strings.Contains(value, "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}
