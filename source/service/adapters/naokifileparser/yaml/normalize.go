package yaml

import (
	"bytes"
	"sort"
	"strings"

	"naokiagents/service/core/domain/naokifile"

	"gopkg.in/yaml.v3"
)

// canonicalize renders n into the canonical NAOKIFILE byte form:
// COMPILER + TAG + IMAGE + WORKFLOWS in fixed order, UPPERCASE
// structural keys, BUILD/VERIFY/SCRIPTS as flat ordered lists of {RUN:}
// mappings, RUN bodies emitted as YAML literal blocks where appropriate.
// The result is byte-stable and idempotent under re-parse.
func canonicalize(n naokifile.Naokifile) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode}

	if n.Compiler != "" {
		appendKV(root, "COMPILER", plainScalar(n.Compiler))
	}
	if n.Tag != "" {
		appendKV(root, "TAG", plainScalar(n.Tag))
	}
	if !imageIsZero(n.Image) {
		appendKV(root, "IMAGE", imageNode(n.Image))
	}
	if !workflowsIsZero(n.Workflows) {
		appendKV(root, "WORKFLOWS", workflowsNode(n.Workflows))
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

func imageNode(img naokifile.Image) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if img.Name != "" {
		appendKV(m, "NAME", plainScalar(img.Name))
	}
	if img.Base != "" {
		appendKV(m, "BASE", plainScalar(img.Base))
	}
	if img.Workdir != "" {
		appendKV(m, "WORKDIR", plainScalar(img.Workdir))
	}
	if len(img.Cmd) > 0 {
		appendKV(m, "CMD", stringListNode(img.Cmd))
	}
	if len(img.Args) > 0 {
		appendKV(m, "ARGS", stringMapNode(img.Args, plainScalar))
	}
	if len(img.Envs) > 0 {
		appendKV(m, "ENVS", stringMapNode(img.Envs, plainScalar))
	}
	if len(img.Build.Steps) > 0 {
		appendKV(m, "BUILD", stepListNode(img.Build.Steps, runScalar))
	}
	if len(img.Verify.Steps) > 0 {
		appendKV(m, "VERIFY", stepListNode(img.Verify.Steps, runScalar))
	}
	return m
}

func workflowsNode(w naokifile.Workflows) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if !runtimeIsZero(w.Runtime) {
		appendKV(m, "RUNTIME", runtimeNode(w.Runtime, plainScalar))
	}
	if len(w.Scripts) > 0 {
		scripts := &yaml.Node{Kind: yaml.MappingNode}
		for _, name := range sortedScriptNames(w.Scripts) {
			appendKV(scripts, name, stepListNode(w.Scripts[name].Steps, runScalar))
		}
		appendKV(m, "SCRIPTS", scripts)
	}
	return m
}

func runtimeNode(rt naokifile.Runtime, scalar func(string) *yaml.Node) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if rt.CPU != "" {
		appendKV(m, "CPU", scalar(rt.CPU))
	}
	if rt.Memory != "" {
		appendKV(m, "MEMORY", scalar(rt.Memory))
	}
	if rt.Timeout != "" {
		appendKV(m, "TIMEOUT", scalar(rt.Timeout))
	}
	if len(rt.Envs) > 0 {
		appendKV(m, "ENVS", stringMapNode(rt.Envs, scalar))
	}
	if len(rt.Secrets) > 0 {
		appendKV(m, "SECRETS", stringMapNode(rt.Secrets, scalar))
	}
	return m
}

// sortedScriptNames keeps WORKFLOWS.SCRIPTS map iteration deterministic
// in the canonical output.
func sortedScriptNames(m map[string]naokifile.Script) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func sortedStringMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// stepListNode emits BUILD/VERIFY/SCRIPTS as a flat ordered sequence of
// {RUN: ...} mappings. The scalar fn lets callers pick plain or quoted
// styling for the RUN body.
func stepListNode(steps []naokifile.Step, scalar func(string) *yaml.Node) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, s := range steps {
		item := &yaml.Node{Kind: yaml.MappingNode}
		appendKV(item, "RUN", scalar(s.Run))
		seq.Content = append(seq.Content, item)
	}
	return seq
}

func stringListNode(xs []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, x := range xs {
		seq.Content = append(seq.Content, plainScalar(x))
	}
	return seq
}

// stringMapNode emits a string-string map sorted by key for deterministic
// output. Used by IMAGE.ARGS, IMAGE.ENVS, RUNTIME.ENVS, RUNTIME.SECRETS.
func stringMapNode(m map[string]string, scalar func(string) *yaml.Node) *yaml.Node {
	out := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range sortedStringMapKeys(m) {
		appendKV(out, k, scalar(m[k]))
	}
	return out
}

func appendKV(m *yaml.Node, key string, val *yaml.Node) {
	m.Content = append(m.Content, keyScalar(key), val)
}

func keyScalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Tag: "!!str"}
}

func plainScalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Tag: "!!str"}
}

// runScalar picks a stable YAML style for a RUN command body.
// Multi-line or YAML-significant content uses block-literal style ("|"),
// which round-trips cleanly because the parser strips the trailing
// newline added by the literal style indicator.
func runScalar(s string) *yaml.Node {
	style := yaml.Style(0)
	if needsLiteral(s) {
		style = yaml.LiteralStyle
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Tag: "!!str", Style: style}
}

func needsLiteral(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, "\n") {
		return true
	}
	if s != strings.TrimSpace(s) {
		return true
	}
	if strings.ContainsAny(s, "#:&*!|>'\"%@`") {
		return true
	}
	switch s[0] {
	case '-', '?', '[', '{', ',':
		return true
	}
	return false
}

func imageIsZero(i naokifile.Image) bool {
	return i.Name == "" && i.Base == "" && i.Workdir == "" &&
		len(i.Cmd) == 0 && len(i.Args) == 0 && len(i.Envs) == 0 &&
		len(i.Build.Steps) == 0 && len(i.Verify.Steps) == 0
}

func workflowsIsZero(w naokifile.Workflows) bool {
	return runtimeIsZero(w.Runtime) && len(w.Scripts) == 0
}

func runtimeIsZero(rt naokifile.Runtime) bool {
	return rt.CPU == "" && rt.Memory == "" && rt.Timeout == "" &&
		len(rt.Envs) == 0 && len(rt.Secrets) == 0
}
