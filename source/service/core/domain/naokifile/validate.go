package naokifile

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Warning is a soft lint finding.
type Warning struct {
	Path    string
	Message string
}

var (
	tagPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

	devInBuildPattern = regexp.MustCompile(`^\s*(npm|pnpm|yarn)\s+(install|ci)\b`)
	buildInDevPattern = regexp.MustCompile(`^\s*(apk\s+add|apt-get\s+install|yum\s+install|dnf\s+install)\b`)
	scriptNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	envNamePattern    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	setPattern        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=.+$`)

	chainSplitRE = regexp.MustCompile(`\s*(?:&&|;)\s*`)

	chainWhitelist = []*regexp.Regexp{
		regexp.MustCompile(`^apt-get\s+update(\s.*)?$`),
		regexp.MustCompile(`^apt-get\s+install\b.*`),
		regexp.MustCompile(`^apk\s+update(\s.*)?$`),
		regexp.MustCompile(`^apk\s+add\b.*`),
		regexp.MustCompile(`^rm\s+-rf\s+/var/lib/apt/lists/\*\s*$`),
	}
)

// Validate returns nil if n is semantically well-formed.
func Validate(n Naokifile) error {
	var errs []error

	if strings.TrimSpace(n.Compiler) == "" {
		errs = append(errs, errors.New("COMPILER is required"))
	}

	if strings.TrimSpace(n.Image.Name) == "" {
		errs = append(errs, errors.New("IMAGE.NAME is required"))
	}
	if strings.TrimSpace(n.Image.Base) == "" {
		errs = append(errs, errors.New("IMAGE.BASE is required"))
	}
	if len(n.Image.Build) == 0 {
		errs = append(errs, errors.New("IMAGE.BUILD must contain at least one action"))
	}
	validateScript(&errs, "IMAGE.BUILD", n.Image.Build)
	validateScript(&errs, "IMAGE.VERIFY", n.Image.Verify)

	if strings.TrimSpace(n.Image.Workdir) == "" {
		errs = append(errs, errors.New("IMAGE.WORKDIR is required"))
	} else if !strings.HasPrefix(n.Image.Workdir, "/") {
		errs = append(errs, fmt.Errorf("IMAGE.WORKDIR must be an absolute path, got %q", n.Image.Workdir))
	}

	if n.Image.Cmd != nil {
		if len(n.Image.Cmd) == 0 {
			errs = append(errs, errors.New("IMAGE.CMD must be non-empty when set"))
		}
		for i, arg := range n.Image.Cmd {
			if arg == "" {
				errs = append(errs, fmt.Errorf("IMAGE.CMD[%d] is empty", i))
			}
		}
	}
	if _, err := n.Image.ResolvedPorts(); err != nil {
		errs = append(errs, err)
	}

	validateEnvironmentScope(&errs, "$root.ENVIRONMENT", n.Environment, envScopeRoot)
	validateEnvironmentScope(&errs, "IMAGE.ENVIRONMENT", n.Image.Environment, envScopeImage)
	validateEnvironmentScope(&errs, "WORKFLOWS.ENVIRONMENT", n.Workflows.Environment, envScopeWorkflows)

	if strings.TrimSpace(n.Tag) == "" {
		errs = append(errs, errors.New("TAG is required"))
	} else if !tagPattern.MatchString(n.Tag) {
		errs = append(errs, fmt.Errorf("TAG %q must match %s", n.Tag, tagPattern.String()))
	}

	if _, ok := n.Workflows.Scripts[SetupScriptName]; !ok {
		errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s is required", SetupScriptName))
	}
	if _, ok := n.Workflows.Scripts[RunScriptName]; !ok {
		errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s is required", RunScriptName))
	}

	for _, name := range sortedScriptNames(n.Workflows.Scripts) {
		script := n.Workflows.Scripts[name]
		if !scriptNamePattern.MatchString(name) {
			errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS key %q must match %s", name, scriptNamePattern.String()))
		}
		if len(script) == 0 {
			errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s must contain at least one action", name))
		}
		validateScript(&errs, fmt.Sprintf("WORKFLOWS.SCRIPTS.%s", name), script)
	}

	return errors.Join(errs...)
}

type envScope int

const (
	envScopeRoot envScope = iota
	envScopeImage
	envScopeWorkflows
)

func validateEnvironmentScope(errs *[]error, where string, e Environment, scope envScope) {
	if t := strings.TrimSpace(e.Timeout); t != "" {
		if _, err := time.ParseDuration(t); err != nil {
			*errs = append(*errs, fmt.Errorf("%s.TIMEOUT %q is not a valid duration: %v", where, t, err))
		}
	}
	for _, k := range sortedMapKeys(e.Arguments) {
		if scope == envScopeWorkflows {
			*errs = append(*errs, fmt.Errorf("%s.ARGUMENTS is not allowed at WORKFLOWS scope", where))
			break
		}
		if !envNamePattern.MatchString(k) {
			*errs = append(*errs, fmt.Errorf("%s.ARGUMENTS key %q must match %s", where, k, envNamePattern.String()))
		}
	}
	for _, k := range sortedMapKeys(e.Variables) {
		if !envNamePattern.MatchString(k) {
			*errs = append(*errs, fmt.Errorf("%s.VARIABLES key %q must match %s", where, k, envNamePattern.String()))
		}
	}
	if scope == envScopeImage {
		if strings.TrimSpace(e.CPU) != "" || strings.TrimSpace(e.Memory) != "" || strings.TrimSpace(e.Timeout) != "" {
			*errs = append(*errs, fmt.Errorf("%s scheduler keys (CPU/MEMORY/TIMEOUT) are not allowed at IMAGE scope", where))
		}
	}
}

// ValidateScript checks a standalone NScript body (list of actions).
// where is a path prefix for diagnostics (e.g. "script:SETUP.yml").
func ValidateScript(where string, script Script) error {
	var errs []error
	validateScript(&errs, where, script)
	return errors.Join(errs...)
}

func validateScript(errs *[]error, path string, script Script) {
	var walk func(string, []Action)
	walk = func(prefix string, actions []Action) {
		for i, a := range actions {
			item := fmt.Sprintf("%s[%d]", prefix, i)
			switch a.Kind {
			case ActionRun:
				if strings.TrimSpace(a.Run) == "" {
					*errs = append(*errs, fmt.Errorf("%s.RUN is empty", item))
				}
			case ActionSet:
				if !setPattern.MatchString(strings.TrimSpace(a.Set)) {
					*errs = append(*errs, fmt.Errorf("%s.SET %q must be NAME=value", item, a.Set))
				} else {
					name := strings.SplitN(a.Set, "=", 2)[0]
					if !envNamePattern.MatchString(name) {
						*errs = append(*errs, fmt.Errorf("%s.SET name %q must match %s", item, name, envNamePattern.String()))
					}
				}
			case ActionStep:
				if strings.TrimSpace(a.Label) == "" {
					*errs = append(*errs, fmt.Errorf("%s.STEP label is empty", item))
				}
				if len(a.Actions) == 0 {
					*errs = append(*errs, fmt.Errorf("%s.STEP.%s ACTIONS is empty", item, a.Label))
				}
				walk(item+".STEP."+a.Label, a.Actions)
			case ActionParallel:
				if strings.TrimSpace(a.Label) == "" {
					*errs = append(*errs, fmt.Errorf("%s.PARALLEL label is empty", item))
				}
				if len(a.Actions) == 0 {
					*errs = append(*errs, fmt.Errorf("%s.PARALLEL.%s ACTIONS is empty", item, a.Label))
				}
				walk(item+".PARALLEL."+a.Label, a.Actions)
			default:
				*errs = append(*errs, fmt.Errorf("%s has unknown action kind %q", item, a.Kind))
			}
		}
	}
	walk(path, script)
}

// Lint returns soft heuristic warnings.
func Lint(n Naokifile) []Warning {
	var ws []Warning
	lintScriptRuns(&ws, "IMAGE.BUILD", n.Image.Build, devInBuildPattern, "package-manager install command likely belongs in WORKFLOWS.SCRIPTS.SETUP, not IMAGE.BUILD", "")
	lintScriptRuns(&ws, "IMAGE.VERIFY", n.Image.Verify, nil, "", "")
	for _, name := range sortedScriptNames(n.Workflows.Scripts) {
		lintScriptRuns(&ws, "WORKFLOWS.SCRIPTS."+name, n.Workflows.Scripts[name], buildInDevPattern, "system package install likely belongs in IMAGE.BUILD, not WORKFLOWS.SCRIPTS", name)
	}
	return ws
}

func lintScriptRuns(ws *[]Warning, prefix string, script Script, devPattern *regexp.Regexp, devMsg, _ string) {
	var walk func(string, []Action)
	walk = func(p string, actions []Action) {
		for i, a := range actions {
			switch a.Kind {
			case ActionRun:
				path := fmt.Sprintf("%s[%d].RUN", p, i)
				if devPattern != nil && firstLineMatches(a.Run, devPattern) {
					*ws = append(*ws, Warning{Path: path, Message: devMsg})
				}
				if w := lintAndChain(path, a.Run); w != nil {
					*ws = append(*ws, *w)
				}
			case ActionStep:
				walk(p+fmt.Sprintf("[%d].STEP.%s", i, a.Label), a.Actions)
			case ActionParallel:
				walk(p+fmt.Sprintf("[%d].PARALLEL.%s", i, a.Label), a.Actions)
			}
		}
	}
	walk(prefix, script)
}

func lintAndChain(path, run string) *Warning {
	first := run
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	first = strings.TrimSpace(first)
	if first == "" {
		return nil
	}
	if !strings.Contains(first, "&&") && !strings.Contains(first, ";") {
		return nil
	}
	segs := chainSplitRE.Split(first, -1)
	if len(segs) <= 1 {
		return nil
	}
	for _, seg := range segs {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if !chainSegmentAllowed(seg) {
			return &Warning{
				Path:    path,
				Message: "chain commands across separate RUN steps; only the apt/apk update+install idiom may share a line",
			}
		}
	}
	return nil
}

func chainSegmentAllowed(seg string) bool {
	for _, re := range chainWhitelist {
		if re.MatchString(seg) {
			return true
		}
	}
	return false
}

func firstLineMatches(s string, re *regexp.Regexp) bool {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return re.MatchString(s)
}

func sortedScriptNames(m map[string]Script) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
