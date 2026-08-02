// Package yaml implements [output.NaokifileParser] for YAML-encoded
// NAOKIFILE source text (v2 dialect).
package yaml

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"

	"gopkg.in/yaml.v3"
)

// SupportedCompilerVersions enumerates the COMPILER values this parser can decode.
var SupportedCompilerVersions = []string{"1.0"}

type Parser struct{}

var _ output.NaokifileParser = Parser{}

// New is stateless — equivalent to the zero value.
func New() Parser { return Parser{} }

func (Parser) Parse(_ context.Context, text []byte) (naokifile.ParseResult, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(text, &root); err != nil {
		return naokifile.ParseResult{}, fmt.Errorf("naokifile: yaml: %w", err)
	}
	n, err := decodeRoot(&root)
	if err != nil {
		return naokifile.ParseResult{}, err
	}
	if !isCompilerSupported(n.Compiler) {
		return naokifile.ParseResult{}, fmt.Errorf("naokifile: unsupported COMPILER %q (supported: %v)",
			n.Compiler, SupportedCompilerVersions)
	}
	out, err := canonicalize(n)
	if err != nil {
		return naokifile.ParseResult{}, err
	}
	return naokifile.ParseResult{Naokifile: n, NormalizedBytes: out}, nil
}

// ParseScript decodes a standalone NScript YAML document (sequence of actions).
// where is a diagnostic path prefix (e.g. "script:SETUP.yml").
func (Parser) ParseScript(text []byte, where string) (naokifile.Script, error) {
	if strings.TrimSpace(where) == "" {
		where = "script"
	}
	var root yaml.Node
	if err := yaml.Unmarshal(text, &root); err != nil {
		return nil, fmt.Errorf("naokifile: %s: yaml: %w", where, err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil, fmt.Errorf("naokifile: %s: empty document", where)
	}
	return decodeNScript(root.Content[0], where)
}

func isCompilerSupported(v string) bool {
	for _, s := range SupportedCompilerVersions {
		if s == v {
			return true
		}
	}
	return false
}

func decodeRoot(root *yaml.Node) (naokifile.Naokifile, error) {
	var n naokifile.Naokifile
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return n, fmt.Errorf("naokifile: empty document")
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode {
		return n, fmt.Errorf("naokifile: top-level must be a mapping")
	}
	seen := map[string]bool{}
	for i := 0; i < len(top.Content); i += 2 {
		raw := top.Content[i].Value
		k := strings.ToUpper(raw)
		if seen[k] {
			return n, fmt.Errorf("naokifile: duplicate top-level key %q", raw)
		}
		seen[k] = true
		v := top.Content[i+1]
		switch k {
		case "COMPILER":
			s, err := compilerScalar(v)
			if err != nil {
				return n, err
			}
			n.Compiler = s
		case "TAG":
			s, err := scalarString(v, "TAG")
			if err != nil {
				return n, err
			}
			n.Tag = s
		case "ENVIRONMENT":
			env, err := decodeEnvironment(v, "$root.ENVIRONMENT")
			if err != nil {
				return n, err
			}
			n.Environment = env
		case "IMAGE":
			img, err := decodeImage(v)
			if err != nil {
				return n, err
			}
			n.Image = img
		case "WORKFLOWS":
			w, err := decodeWorkflows(v)
			if err != nil {
				return n, err
			}
			n.Workflows = w
		default:
			return n, fmt.Errorf("naokifile: unknown top-level key %q", raw)
		}
	}
	if !seen["COMPILER"] {
		return n, fmt.Errorf("naokifile: COMPILER is required at top level")
	}
	return n, nil
}

func compilerScalar(v *yaml.Node) (string, error) {
	if v.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("naokifile: COMPILER must be a scalar string")
	}
	return v.Value, nil
}

func decodeImage(v *yaml.Node) (naokifile.Image, error) {
	var img naokifile.Image
	if v.Kind != yaml.MappingNode {
		return img, fmt.Errorf("naokifile: IMAGE must be a mapping")
	}
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		k := strings.ToUpper(raw)
		c := v.Content[i+1]
		switch k {
		case "NAME":
			s, err := scalarString(c, "IMAGE.NAME")
			if err != nil {
				return img, err
			}
			img.Name = s
		case "BASE":
			s, err := scalarString(c, "IMAGE.BASE")
			if err != nil {
				return img, err
			}
			img.Base = s
		case "WORKDIR":
			s, err := scalarString(c, "IMAGE.WORKDIR")
			if err != nil {
				return img, err
			}
			img.Workdir = s
		case "CMD":
			list, err := decodeStringList(c, "IMAGE.CMD")
			if err != nil {
				return img, err
			}
			img.Cmd = list
		case "PORTS":
			list, err := decodeStringList(c, "IMAGE.PORTS")
			if err != nil {
				return img, err
			}
			img.Ports = list
		case "ENVIRONMENT":
			env, err := decodeEnvironment(c, "IMAGE.ENVIRONMENT")
			if err != nil {
				return img, err
			}
			img.Environment = env
		case "BUILD":
			script, err := decodeScript(c, "IMAGE.BUILD")
			if err != nil {
				return img, err
			}
			img.Build = script
		case "VERIFY":
			script, err := decodeScript(c, "IMAGE.VERIFY")
			if err != nil {
				return img, err
			}
			img.Verify = script
		case "ARGS", "ENVS":
			return img, fmt.Errorf("naokifile: IMAGE.%s was renamed to IMAGE.ENVIRONMENT in v2", k)
		default:
			return img, fmt.Errorf("naokifile: unknown IMAGE key %q", raw)
		}
	}
	return img, nil
}

func decodeWorkflows(v *yaml.Node) (naokifile.Workflows, error) {
	var w naokifile.Workflows
	if v.Kind != yaml.MappingNode {
		return w, fmt.Errorf("naokifile: WORKFLOWS must be a mapping")
	}
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		k := strings.ToUpper(raw)
		c := v.Content[i+1]
		switch k {
		case "ENVIRONMENT":
			env, err := decodeEnvironment(c, "WORKFLOWS.ENVIRONMENT")
			if err != nil {
				return w, err
			}
			w.Environment = env
		case "SCRIPTS":
			scripts, err := decodeScripts(c)
			if err != nil {
				return w, err
			}
			w.Scripts = scripts
		case "RUNTIME":
			return w, fmt.Errorf("naokifile: WORKFLOWS.RUNTIME was renamed to WORKFLOWS.ENVIRONMENT in v2")
		default:
			return w, fmt.Errorf("naokifile: unknown WORKFLOWS key %q", raw)
		}
	}
	return w, nil
}

func decodeEnvironment(v *yaml.Node, where string) (naokifile.Environment, error) {
	var env naokifile.Environment
	if v.Kind != yaml.MappingNode {
		return env, fmt.Errorf("naokifile: %s must be a mapping", where)
	}
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		k := strings.ToUpper(raw)
		c := v.Content[i+1]
		switch k {
		case "ARGUMENTS":
			m, err := decodeStringMap(c, where+".ARGUMENTS")
			if err != nil {
				return env, err
			}
			env.Arguments = m
		case "VARIABLES":
			m, err := decodeStringMap(c, where+".VARIABLES")
			if err != nil {
				return env, err
			}
			env.Variables = m
		case "CPU":
			s, err := scalarString(c, where+".CPU")
			if err != nil {
				return env, err
			}
			env.CPU = s
		case "MEMORY":
			s, err := scalarString(c, where+".MEMORY")
			if err != nil {
				return env, err
			}
			env.Memory = s
		case "TIMEOUT":
			s, err := scalarString(c, where+".TIMEOUT")
			if err != nil {
				return env, err
			}
			env.Timeout = s
		case "ENVS", "SECRETS", "ARGS":
			return env, fmt.Errorf("naokifile: %s.%s was renamed in v2 (use VARIABLES or drop SECRETS)", where, k)
		default:
			return env, fmt.Errorf("naokifile: unknown %s key %q", where, raw)
		}
	}
	return env, nil
}

func decodeScripts(v *yaml.Node) (map[string]naokifile.Script, error) {
	if v.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("naokifile: WORKFLOWS.SCRIPTS must be a mapping")
	}
	out := make(map[string]naokifile.Script, len(v.Content)/2)
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		name := strings.ToUpper(raw)
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("naokifile: duplicate WORKFLOWS.SCRIPTS key %q", raw)
		}
		body := v.Content[i+1]
		script, err := decodeScript(body, fmt.Sprintf("WORKFLOWS.SCRIPTS.%s", name))
		if err != nil {
			return nil, err
		}
		out[name] = script
	}
	return out, nil
}

func decodeScript(v *yaml.Node, where string) (naokifile.Script, error) {
	if v.Kind == yaml.ScalarNode {
		return nil, fmt.Errorf("naokifile: %s .nscript references are not supported", where)
	}
	return decodeNScript(v, where)
}

func decodeNScript(v *yaml.Node, where string) (naokifile.Script, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("naokifile: %s must be a list of actions", where)
	}
	out := make(naokifile.Script, 0, len(v.Content))
	for i, item := range v.Content {
		a, err := decodeAction(item, fmt.Sprintf("%s[%d]", where, i))
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func decodeAction(v *yaml.Node, where string) (naokifile.Action, error) {
	if v.Kind != yaml.MappingNode {
		return naokifile.Action{}, fmt.Errorf("naokifile: %s must be a mapping", where)
	}
	if len(v.Content) == 0 {
		return naokifile.Action{}, fmt.Errorf("naokifile: %s is empty", where)
	}

	var discriminant string
	var run, set, label string
	var childActions []naokifile.Action

	for i := 0; i < len(v.Content); i += 2 {
		rawk := v.Content[i].Value
		kk := strings.ToUpper(rawk)
		cc := v.Content[i+1]
		switch kk {
		case "RUN":
			if discriminant != "" {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s has multiple action discriminants", where)
			}
			discriminant = kk
			if cc.Kind != yaml.ScalarNode {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s.RUN must be a scalar", where)
			}
			run = strings.TrimRight(cc.Value, "\n")
		case "SET":
			if discriminant != "" {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s has multiple action discriminants", where)
			}
			discriminant = kk
			if cc.Kind != yaml.ScalarNode {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s.SET must be a scalar", where)
			}
			set = cc.Value
		case "STEP", "PARALLEL":
			if discriminant != "" {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s has multiple action discriminants", where)
			}
			discriminant = kk
			if cc.Kind != yaml.ScalarNode {
				return naokifile.Action{}, fmt.Errorf("naokifile: %s.%s label must be a scalar", where, kk)
			}
			label = cc.Value
		case "ACTIONS":
			var err error
			childActions, err = decodeNScript(cc, where)
			if err != nil {
				return naokifile.Action{}, err
			}
		default:
			return naokifile.Action{}, fmt.Errorf("naokifile: unknown %s key %q", where, rawk)
		}
	}

	switch discriminant {
	case "RUN":
		if len(v.Content) > 2 {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.RUN must be the only key", where)
		}
		return naokifile.Action{Kind: naokifile.ActionRun, Run: run}, nil
	case "SET":
		if len(v.Content) > 2 {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.SET must be the only key", where)
		}
		return naokifile.Action{Kind: naokifile.ActionSet, Set: set}, nil
	case "STEP":
		if label == "" {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.STEP label is required", where)
		}
		if len(childActions) == 0 {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.STEP.%s ACTIONS is required", where, label)
		}
		return naokifile.Action{Kind: naokifile.ActionStep, Label: label, Actions: childActions}, nil
	case "PARALLEL":
		if label == "" {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.PARALLEL label is required", where)
		}
		if len(childActions) == 0 {
			return naokifile.Action{}, fmt.Errorf("naokifile: %s.PARALLEL.%s ACTIONS is required", where, label)
		}
		return naokifile.Action{Kind: naokifile.ActionParallel, Label: label, Actions: childActions}, nil
	default:
		return naokifile.Action{}, fmt.Errorf("naokifile: %s missing action discriminant", where)
	}
}

func decodeStringList(v *yaml.Node, where string) ([]string, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("naokifile: %s must be a list of strings", where)
	}
	out := make([]string, 0, len(v.Content))
	for _, item := range v.Content {
		if item.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("naokifile: %s entries must be strings", where)
		}
		out = append(out, item.Value)
	}
	return out, nil
}

func decodeStringMap(v *yaml.Node, where string) (map[string]string, error) {
	if v.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("naokifile: %s must be a mapping", where)
	}
	out := make(map[string]string, len(v.Content)/2)
	for i := 0; i < len(v.Content); i += 2 {
		key := v.Content[i].Value
		val := v.Content[i+1]
		if val.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("naokifile: %s.%s must be a scalar string", where, key)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("naokifile: duplicate %s key %q", where, key)
		}
		out[key] = val.Value
	}
	return out, nil
}

func scalarString(v *yaml.Node, where string) (string, error) {
	if v.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("naokifile: %s must be a scalar string", where)
	}
	return v.Value, nil
}
