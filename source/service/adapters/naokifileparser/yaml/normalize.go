package yaml

import (
	"bytes"
	"sort"
	"strings"

	"naokiagents/service/core/domain/naokifile"

	"gopkg.in/yaml.v3"
)

func canonicalize(n naokifile.Naokifile) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode}

	if n.Compiler != "" {
		appendKV(root, "COMPILER", plainScalar(n.Compiler))
	}
	if n.Tag != "" {
		appendKV(root, "TAG", plainScalar(n.Tag))
	}
	if !n.Environment.IsZero() {
		appendKV(root, "ENVIRONMENT", environmentNode(n.Environment, plainScalar))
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
	if len(img.Ports) > 0 {
		appendKV(m, "PORTS", stringListNode(img.Ports))
	}
	if !img.Environment.IsZero() {
		appendKV(m, "ENVIRONMENT", environmentNode(img.Environment, plainScalar))
	}
	if len(img.Build) > 0 {
		appendKV(m, "BUILD", scriptNode(img.Build, runScalar))
	}
	if len(img.Verify) > 0 {
		appendKV(m, "VERIFY", scriptNode(img.Verify, runScalar))
	}
	return m
}

func workflowsNode(w naokifile.Workflows) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if !w.Environment.IsZero() {
		appendKV(m, "ENVIRONMENT", environmentNode(w.Environment, plainScalar))
	}
	if len(w.Scripts) > 0 {
		scripts := &yaml.Node{Kind: yaml.MappingNode}
		for _, name := range sortedScriptNames(w.Scripts) {
			appendKV(scripts, name, scriptNode(w.Scripts[name], runScalar))
		}
		appendKV(m, "SCRIPTS", scripts)
	}
	return m
}

func environmentNode(e naokifile.Environment, scalar func(string) *yaml.Node) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	if len(e.Arguments) > 0 {
		appendKV(m, "ARGUMENTS", stringMapNode(e.Arguments, scalar))
	}
	if len(e.Variables) > 0 {
		appendKV(m, "VARIABLES", stringMapNode(e.Variables, scalar))
	}
	if e.CPU != "" {
		appendKV(m, "CPU", scalar(e.CPU))
	}
	if e.Memory != "" {
		appendKV(m, "MEMORY", scalar(e.Memory))
	}
	if e.Timeout != "" {
		appendKV(m, "TIMEOUT", scalar(e.Timeout))
	}
	return m
}

func scriptNode(script naokifile.Script, runScalarFn func(string) *yaml.Node) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, a := range script {
		seq.Content = append(seq.Content, actionNode(a, runScalarFn))
	}
	return seq
}

func actionNode(a naokifile.Action, runScalarFn func(string) *yaml.Node) *yaml.Node {
	item := &yaml.Node{Kind: yaml.MappingNode}
	switch a.Kind {
	case naokifile.ActionRun:
		appendKV(item, "RUN", runScalarFn(a.Run))
	case naokifile.ActionSet:
		appendKV(item, "SET", plainScalar(a.Set))
	case naokifile.ActionStep:
		appendKV(item, "STEP", plainScalar(a.Label))
		appendKV(item, "ACTIONS", scriptNode(a.Actions, runScalarFn))
	case naokifile.ActionParallel:
		appendKV(item, "PARALLEL", plainScalar(a.Label))
		appendKV(item, "ACTIONS", scriptNode(a.Actions, runScalarFn))
	}
	return item
}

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

func stringListNode(xs []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, x := range xs {
		seq.Content = append(seq.Content, plainScalar(x))
	}
	return seq
}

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
		len(i.Cmd) == 0 && len(i.Ports) == 0 && i.Environment.IsZero() &&
		len(i.Build) == 0 && len(i.Verify) == 0
}

func workflowsIsZero(w naokifile.Workflows) bool {
	return w.Environment.IsZero() && len(w.Scripts) == 0
}
