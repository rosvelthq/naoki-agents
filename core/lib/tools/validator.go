package tools

import (
	"fmt"
	"path/filepath"
	"strings"
)

// DefaultMaxStringParamLen is the default cap for string param length (e.g. content, command).
const DefaultMaxStringParamLen = 512 * 1024

// Path param names that receive path normalization and boundary checks.
var defaultPathParamNames = []string{"path", "working_dir"}

// ValidatorOpts configures the ActionValidator.
type ValidatorOpts struct {
	// PathRoot, if non-empty, is the root directory for path params. Paths are resolved
	// relative to PathRoot and must stay under it (no .. escape).
	PathRoot string
	// MaxStringParamLen caps the length of string params (0 = DefaultMaxStringParamLen).
	MaxStringParamLen int
	// PathParamNames are param keys treated as filesystem paths (default: path, working_dir).
	PathParamNames []string
}

// ActionValidator validates director-produced Calls before execution.
// It does not execute; it only checks allowlist, param schema, path bounds, and size limits.
type ActionValidator struct {
	specByTool map[string]Spec
	opts       ValidatorOpts
}

// NewValidator builds an ActionValidator from the executor's provider (allowlist + param schema).
func NewValidator(provider Provider, opts ValidatorOpts) *ActionValidator {
	specByTool := make(map[string]Spec)
	for _, s := range provider.Specs() {
		specByTool[s.Name] = s
	}
	if opts.MaxStringParamLen == 0 {
		opts.MaxStringParamLen = DefaultMaxStringParamLen
	}
	if len(opts.PathParamNames) == 0 {
		opts.PathParamNames = defaultPathParamNames
	}
	return &ActionValidator{specByTool: specByTool, opts: opts}
}

// Validate returns nil if the call is allowed and well-formed; otherwise an error with reason.
// It may mutate call.Params in place (e.g. path normalization for path and working_dir params).
func (v *ActionValidator) Validate(call Call) error {
	if call.Tool == "" {
		return fmt.Errorf("missing tool name")
	}
	spec, ok := v.specByTool[call.Tool]
	if !ok {
		return fmt.Errorf("unknown tool %q — not in allowlist", call.Tool)
	}
	if call.Params == nil {
		call.Params = make(map[string]interface{})
	}

	paramNames := make(map[string]Param)
	for _, p := range spec.Parameters {
		paramNames[p.Name] = p
	}

	// Required params
	for _, p := range spec.Parameters {
		if !p.Required {
			continue
		}
		val, ok := call.Params[p.Name]
		if !ok || val == nil {
			return fmt.Errorf("missing required param %q for tool %s", p.Name, call.Tool)
		}
	}

	// All keys must be known; type-check and apply limits
	for key, val := range call.Params {
		p, ok := paramNames[key]
		if !ok {
			return fmt.Errorf("unknown param %q for tool %s", key, call.Tool)
		}
		if err := v.checkParamTypeAndLimits(call.Tool, p, val); err != nil {
			return err
		}
	}

	// Path params: normalize and enforce boundary
	for _, name := range v.opts.PathParamNames {
		if _, ok := paramNames[name]; !ok {
			continue
		}
		raw, ok := call.Params[name]
		if !ok || raw == nil {
			continue
		}
		s := fmt.Sprintf("%v", raw)
		if s == "" {
			continue
		}
		clean, err := normalizePathInRoot(s, v.opts.PathRoot)
		if err != nil {
			return fmt.Errorf("param %q: %w", name, err)
		}
		call.Params[name] = clean
	}

	return nil
}

func (v *ActionValidator) checkParamTypeAndLimits(tool string, p Param, val interface{}) error {
	switch p.Type {
	case "string":
		s := fmt.Sprintf("%v", val)
		if len(s) > v.opts.MaxStringParamLen {
			return fmt.Errorf("param %q exceeds max length %d", p.Name, v.opts.MaxStringParamLen)
		}
		return nil
	case "integer":
		switch val.(type) {
		case float64, int, int64:
			return nil
		case string:
			// allow string that looks like number; coercion happens at execution
			return nil
		default:
			return fmt.Errorf("param %q must be integer", p.Name)
		}
	case "boolean":
		switch val.(type) {
		case bool:
			return nil
		case string, float64:
			return nil
		default:
			return fmt.Errorf("param %q must be boolean", p.Name)
		}
	default:
		return nil
	}
}

// normalizePathInRoot cleans the path and, if root is set, resolves it relative to root
// and ensures the result is under root (no .. escape). Returns the path to use.
func normalizePathInRoot(path, root string) (string, error) {
	path = filepath.Clean(path)
	if root == "" {
		return path, nil
	}
	root = filepath.Clean(root)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("invalid path root: %w", err)
	}
	if path == "." {
		return absRoot, nil
	}
	joined := filepath.Join(absRoot, path)
	absJoined, err := filepath.Abs(joined)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	rel, err := filepath.Rel(absRoot, absJoined)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("path escapes root %s", root)
	}
	return absJoined, nil
}
