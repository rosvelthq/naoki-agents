package yaml

import (
	"bytes"
	"strings"

	"naokiagents/service/core/domain/naokifile"

	"gopkg.in/yaml.v3"
)

// MarshalScript renders a standalone NScript body as canonical YAML bytes
// (same scalar style as Normalize / round-trip fixtures).
func (Parser) MarshalScript(script naokifile.Script) ([]byte, error) {
	root := scriptNode(script, runScalar)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Marshal renders n as canonical NAOKIFILE bytes with double-quoted scalars.
func (Parser) Marshal(n naokifile.Naokifile) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode}

	if n.Compiler != "" {
		appendKV(root, "COMPILER", quotedScalar(n.Compiler))
	}
	if n.Tag != "" {
		appendKV(root, "TAG", quotedScalar(n.Tag))
	}
	if !n.Environment.IsZero() {
		appendKV(root, "ENVIRONMENT", environmentNode(n.Environment, quotedScalar))
	}
	if !imageIsZero(n.Image) {
		appendKV(root, "IMAGE", imageNodeQuoted(n.Image))
	}
	if !workflowsIsZero(n.Workflows) {
		appendKV(root, "WORKFLOWS", workflowsNodeQuoted(n.Workflows))
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func imageNodeQuoted(img naokifile.Image) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if img.Name != "" {
		appendKV(m, "NAME", quotedScalar(img.Name))
	}
	if img.Base != "" {
		appendKV(m, "BASE", quotedScalar(img.Base))
	}
	if img.Workdir != "" {
		appendKV(m, "WORKDIR", quotedScalar(img.Workdir))
	}
	if len(img.Cmd) > 0 {
		appendKV(m, "CMD", quotedStringList(img.Cmd))
	}
	if len(img.Ports) > 0 {
		appendKV(m, "PORTS", quotedStringList(img.Ports))
	}
	if !img.Environment.IsZero() {
		appendKV(m, "ENVIRONMENT", environmentNode(img.Environment, quotedScalar))
	}
	if len(img.Build) > 0 {
		appendKV(m, "BUILD", scriptNode(img.Build, runScalarQuoted))
	}
	if len(img.Verify) > 0 {
		appendKV(m, "VERIFY", scriptNode(img.Verify, runScalarQuoted))
	}
	return m
}

func workflowsNodeQuoted(w naokifile.Workflows) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if !w.Environment.IsZero() {
		appendKV(m, "ENVIRONMENT", environmentNode(w.Environment, quotedScalar))
	}
	if len(w.Scripts) == 0 {
		return m
	}
	scripts := &yaml.Node{Kind: yaml.MappingNode}
	for _, name := range sortedScriptNames(w.Scripts) {
		appendKV(scripts, name, scriptNode(w.Scripts[name], runScalarQuoted))
	}
	appendKV(m, "SCRIPTS", scripts)
	return m
}

func quotedStringList(xs []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, x := range xs {
		seq.Content = append(seq.Content, quotedScalar(x))
	}
	return seq
}

func quotedScalar(s string) *yaml.Node {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: s,
		Tag:   "!!str",
		Style: yaml.DoubleQuotedStyle,
	}
}

func runScalarQuoted(s string) *yaml.Node {
	if strings.Contains(s, "\n") {
		return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Tag: "!!str", Style: yaml.LiteralStyle}
	}
	return quotedScalar(s)
}
