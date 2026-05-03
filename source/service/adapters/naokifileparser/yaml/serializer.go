package yaml

import (
	"bytes"
	"strings"

	"naokiagents/service/core/domain/naokifile"

	"gopkg.in/yaml.v3"
)

// Marshal renders n as canonical NAOKIFILE bytes with every string scalar
// in double-quoted style. Section order matches the parser's canonical
// form (COMPILER, TAG, IMAGE, WORKFLOWS). Multi-line RUN bodies stay in
// literal-block style — wrapping a multi-line shell script in double
// quotes would force escapes that no human wants to read.
func (Parser) Marshal(n naokifile.Naokifile) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode}

	if n.Compiler != "" {
		appendKV(root, "COMPILER", quotedScalar(n.Compiler))
	}
	if n.Tag != "" {
		appendKV(root, "TAG", quotedScalar(n.Tag))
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
	if len(img.Args) > 0 {
		appendKV(m, "ARGS", stringMapNode(img.Args, quotedScalar))
	}
	if len(img.Envs) > 0 {
		appendKV(m, "ENVS", stringMapNode(img.Envs, quotedScalar))
	}
	if len(img.Build.Steps) > 0 {
		appendKV(m, "BUILD", stepListNode(img.Build.Steps, runScalarQuoted))
	}
	if len(img.Verify.Steps) > 0 {
		appendKV(m, "VERIFY", stepListNode(img.Verify.Steps, runScalarQuoted))
	}
	return m
}

func workflowsNodeQuoted(w naokifile.Workflows) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if !runtimeIsZero(w.Runtime) {
		appendKV(m, "RUNTIME", runtimeNode(w.Runtime, quotedScalar))
	}
	if len(w.Scripts) == 0 {
		return m
	}
	scripts := &yaml.Node{Kind: yaml.MappingNode}
	for _, name := range sortedScriptNames(w.Scripts) {
		appendKV(scripts, name, stepListNode(w.Scripts[name].Steps, runScalarQuoted))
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

// runScalarQuoted forces double-quoting for single-line RUNs and falls
// back to literal block style for multi-line bodies, which double quotes
// can't represent without escaping every newline.
func runScalarQuoted(s string) *yaml.Node {
	if strings.Contains(s, "\n") {
		return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Tag: "!!str", Style: yaml.LiteralStyle}
	}
	return quotedScalar(s)
}
