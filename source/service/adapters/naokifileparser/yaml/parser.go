// Package yaml implements [output.NaokifileParser] for YAML-encoded
// NAOKIFILE source text. UPPERCASE canonical keys are accepted as written;
// lowercase / mixed-case structural keys are accepted per the spec and
// normalized to UPPERCASE on output. User-defined script names under
// WORKFLOWS.SCRIPTS are normalized to canonical UPPERCASE.
package yaml

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"

	"gopkg.in/yaml.v3"
)

// SupportedCompilerVersions enumerates the COMPILER values this parser
// can decode. NAOKIFILEs whose COMPILER value is outside this set fail
// to parse with a hard error per spec.
var SupportedCompilerVersions = []string{"1.0"}

// Parser is the v1 YAML implementation of [output.NaokifileParser].
type Parser struct{}

var _ output.NaokifileParser = Parser{}

// New returns a Parser. Stateless — equivalent to the zero value.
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

// compilerScalar accepts both quoted strings ("1.0") and unquoted YAML
// floats (1.0). YAML by default decodes 1.0 as a float scalar with the
// !!float tag; we coerce it back to its source representation so the
// COMPILER field stays a plain string and so "1.0" round-trips losslessly.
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
		case "ARGS":
			m, err := decodeStringMap(c, "IMAGE.ARGS")
			if err != nil {
				return img, err
			}
			img.Args = m
		case "ENVS":
			m, err := decodeStringMap(c, "IMAGE.ENVS")
			if err != nil {
				return img, err
			}
			img.Envs = m
		case "BUILD":
			steps, err := decodeStepList(c, "IMAGE.BUILD")
			if err != nil {
				return img, err
			}
			img.Build = naokifile.Build{Steps: steps}
		case "VERIFY":
			steps, err := decodeStepList(c, "IMAGE.VERIFY")
			if err != nil {
				return img, err
			}
			img.Verify = naokifile.Verify{Steps: steps}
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
		case "RUNTIME":
			rt, err := decodeRuntime(c)
			if err != nil {
				return w, err
			}
			w.Runtime = rt
		case "SCRIPTS":
			scripts, err := decodeScripts(c)
			if err != nil {
				return w, err
			}
			w.Scripts = scripts
		default:
			return w, fmt.Errorf("naokifile: unknown WORKFLOWS key %q", raw)
		}
	}
	return w, nil
}

func decodeRuntime(v *yaml.Node) (naokifile.Runtime, error) {
	var rt naokifile.Runtime
	if v.Kind != yaml.MappingNode {
		return rt, fmt.Errorf("naokifile: WORKFLOWS.RUNTIME must be a mapping")
	}
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		k := strings.ToUpper(raw)
		c := v.Content[i+1]
		switch k {
		case "CPU":
			s, err := scalarString(c, "WORKFLOWS.RUNTIME.CPU")
			if err != nil {
				return rt, err
			}
			rt.CPU = s
		case "MEMORY":
			s, err := scalarString(c, "WORKFLOWS.RUNTIME.MEMORY")
			if err != nil {
				return rt, err
			}
			rt.Memory = s
		case "TIMEOUT":
			s, err := scalarString(c, "WORKFLOWS.RUNTIME.TIMEOUT")
			if err != nil {
				return rt, err
			}
			rt.Timeout = s
		case "ENVS":
			m, err := decodeStringMap(c, "WORKFLOWS.RUNTIME.ENVS")
			if err != nil {
				return rt, err
			}
			rt.Envs = m
		case "SECRETS":
			m, err := decodeStringMap(c, "WORKFLOWS.RUNTIME.SECRETS")
			if err != nil {
				return rt, err
			}
			rt.Secrets = m
		default:
			return rt, fmt.Errorf("naokifile: unknown WORKFLOWS.RUNTIME key %q", raw)
		}
	}
	return rt, nil
}

func decodeScripts(v *yaml.Node) (map[string]naokifile.Script, error) {
	if v.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("naokifile: WORKFLOWS.SCRIPTS must be a mapping")
	}
	out := make(map[string]naokifile.Script, len(v.Content)/2)
	for i := 0; i < len(v.Content); i += 2 {
		raw := v.Content[i].Value
		// Script names are case-insensitive identifiers. We canonicalize
		// to UPPERCASE on the way in so two entries that differ only in
		// case are detected as duplicates.
		name := strings.ToUpper(raw)
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("naokifile: duplicate WORKFLOWS.SCRIPTS key %q", raw)
		}
		body := v.Content[i+1]
		steps, err := decodeStepList(body, fmt.Sprintf("WORKFLOWS.SCRIPTS.%s", name))
		if err != nil {
			return nil, err
		}
		out[name] = naokifile.Script{Steps: steps}
	}
	return out, nil
}

// decodeStepList decodes a flat ordered list of {RUN: ...} mappings. Used
// for IMAGE.BUILD, IMAGE.VERIFY, and every WORKFLOWS.SCRIPTS.<NAME>.
func decodeStepList(v *yaml.Node, where string) ([]naokifile.Step, error) {
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("naokifile: %s must be a list of steps", where)
	}
	steps := make([]naokifile.Step, 0, len(v.Content))
	for _, item := range v.Content {
		if item.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("naokifile: %s entries must be mappings", where)
		}
		var run string
		haveRun := false
		for j := 0; j < len(item.Content); j += 2 {
			rawk := item.Content[j].Value
			kk := strings.ToUpper(rawk)
			cc := item.Content[j+1]
			if kk != "RUN" {
				return nil, fmt.Errorf("naokifile: unknown %s step key %q", where, rawk)
			}
			if cc.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("naokifile: %s[].RUN must be a scalar", where)
			}
			run = strings.TrimRight(cc.Value, "\n")
			haveRun = true
		}
		if !haveRun {
			return nil, fmt.Errorf("naokifile: %s entry missing RUN", where)
		}
		steps = append(steps, naokifile.Step{Run: run})
	}
	return steps, nil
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

// decodeStringMap decodes a YAML mapping into a Go string-to-string map.
// Used for IMAGE.ARGS, IMAGE.ENVS, RUNTIME.ENVS, RUNTIME.SECRETS. Keys
// preserve their source case (env-var names are case-sensitive at the
// shell level); duplicate keys are an error.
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
