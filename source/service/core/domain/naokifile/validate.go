package naokifile

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Warning is a soft lint finding. Path uses dotted UPPERCASE notation
// (e.g. "IMAGE.BUILD[2].RUN"). Warnings never block execution.
type Warning struct {
	Path    string
	Message string
}

var (
	tagPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

	// Heuristic lint patterns.
	devInBuildPattern = regexp.MustCompile(`^\s*(npm|pnpm|yarn)\s+(install|ci)\b`)
	buildInDevPattern = regexp.MustCompile(`^\s*(apk\s+add|apt-get\s+install|yum\s+install|dnf\s+install)\b`)
	scriptNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	envNamePattern    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// Shell-chain split: && or ; with surrounding whitespace.
	chainSplitRE = regexp.MustCompile(`\s*(?:&&|;)\s*`)

	// Segments allowed inside a chained RUN — the canonical Debian/Alpine
	// cache-bust idiom. Anything else in a chain triggers a warning.
	chainWhitelist = []*regexp.Regexp{
		regexp.MustCompile(`^apt-get\s+update(\s.*)?$`),
		regexp.MustCompile(`^apt-get\s+install\b.*`),
		regexp.MustCompile(`^apk\s+update(\s.*)?$`),
		regexp.MustCompile(`^apk\s+add\b.*`),
		regexp.MustCompile(`^rm\s+-rf\s+/var/lib/apt/lists/\*\s*$`),
	}
)

// Validate returns nil if n is semantically well-formed, or a joined
// error listing every detected problem in one pass. Validate is pure
// and cheap — call it after Parse and before Fingerprint.
//
// Validate does NOT check whether n.Compiler is in the implementation's
// supported set; that is the parser's responsibility (it knows which
// dialects it can read). Validate only checks that COMPILER is present.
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
	if len(n.Image.Build.Steps) == 0 {
		errs = append(errs, errors.New("IMAGE.BUILD must contain at least one step"))
	}

	for i, s := range n.Image.Build.Steps {
		if strings.TrimSpace(s.Run) == "" {
			errs = append(errs, fmt.Errorf("IMAGE.BUILD[%d].RUN is empty", i))
		}
	}
	for i, s := range n.Image.Verify.Steps {
		if strings.TrimSpace(s.Run) == "" {
			errs = append(errs, fmt.Errorf("IMAGE.VERIFY[%d].RUN is empty", i))
		}
	}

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

	for _, k := range sortedMapKeys(n.Image.Args) {
		if !envNamePattern.MatchString(k) {
			errs = append(errs, fmt.Errorf("IMAGE.ARGS key %q must match %s", k, envNamePattern.String()))
		}
	}
	for _, k := range sortedMapKeys(n.Image.Envs) {
		if !envNamePattern.MatchString(k) {
			errs = append(errs, fmt.Errorf("IMAGE.ENVS key %q must match %s", k, envNamePattern.String()))
		}
	}

	if strings.TrimSpace(n.Tag) == "" {
		errs = append(errs, errors.New("TAG is required"))
	} else if !tagPattern.MatchString(n.Tag) {
		errs = append(errs, fmt.Errorf("TAG %q must match %s", n.Tag, tagPattern.String()))
	}

	// WORKFLOWS.RUNTIME — opaque CPU/MEMORY, parseable TIMEOUT, env-name
	// keys for ENVS and SECRETS. Reference scheme of SECRETS values is
	// not enforced here (parser is shape-only per spec).
	if t := strings.TrimSpace(n.Workflows.Runtime.Timeout); t != "" {
		if _, err := time.ParseDuration(t); err != nil {
			errs = append(errs, fmt.Errorf("WORKFLOWS.RUNTIME.TIMEOUT %q is not a valid duration: %v", t, err))
		}
	}
	for _, k := range sortedMapKeys(n.Workflows.Runtime.Envs) {
		if !envNamePattern.MatchString(k) {
			errs = append(errs, fmt.Errorf("WORKFLOWS.RUNTIME.ENVS key %q must match %s", k, envNamePattern.String()))
		}
	}
	for _, k := range sortedMapKeys(n.Workflows.Runtime.Secrets) {
		if !envNamePattern.MatchString(k) {
			errs = append(errs, fmt.Errorf("WORKFLOWS.RUNTIME.SECRETS key %q must match %s", k, envNamePattern.String()))
		}
		if strings.TrimSpace(n.Workflows.Runtime.Secrets[k]) == "" {
			errs = append(errs, fmt.Errorf("WORKFLOWS.RUNTIME.SECRETS.%s reference is empty", k))
		}
	}

	// WORKFLOWS.SCRIPTS — setup is required, every script must have ≥1
	// non-empty step, names must be reasonable identifiers.
	if _, ok := n.Workflows.Scripts[SetupScriptName]; !ok {
		errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s is required", SetupScriptName))
	}
	for _, name := range sortedScriptNames(n.Workflows.Scripts) {
		script := n.Workflows.Scripts[name]
		if !scriptNamePattern.MatchString(name) {
			errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS key %q must match %s", name, scriptNamePattern.String()))
		}
		if len(script.Steps) == 0 {
			errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s must contain at least one step", name))
		}
		for i, s := range script.Steps {
			if strings.TrimSpace(s.Run) == "" {
				errs = append(errs, fmt.Errorf("WORKFLOWS.SCRIPTS.%s[%d].RUN is empty", name, i))
			}
		}
	}

	return errors.Join(errs...)
}

// Lint returns soft heuristic warnings. It never returns errors and
// never fails. The usecase decides whether to log, surface, or ignore.
func Lint(n Naokifile) []Warning {
	var ws []Warning
	for i, s := range n.Image.Build.Steps {
		path := fmt.Sprintf("IMAGE.BUILD[%d].RUN", i)
		if firstLineMatches(s.Run, devInBuildPattern) {
			ws = append(ws, Warning{
				Path:    path,
				Message: "package-manager install command likely belongs in WORKFLOWS.SCRIPTS.SETUP, not IMAGE.BUILD",
			})
		}
		if w := lintAndChain(path, s.Run); w != nil {
			ws = append(ws, *w)
		}
	}
	for i, s := range n.Image.Verify.Steps {
		path := fmt.Sprintf("IMAGE.VERIFY[%d].RUN", i)
		if w := lintAndChain(path, s.Run); w != nil {
			ws = append(ws, *w)
		}
	}
	for _, name := range sortedScriptNames(n.Workflows.Scripts) {
		script := n.Workflows.Scripts[name]
		for i, s := range script.Steps {
			path := fmt.Sprintf("WORKFLOWS.SCRIPTS.%s[%d].RUN", name, i)
			if firstLineMatches(s.Run, buildInDevPattern) {
				ws = append(ws, Warning{
					Path:    path,
					Message: "system package install likely belongs in IMAGE.BUILD, not WORKFLOWS.SCRIPTS",
				})
			}
			if w := lintAndChain(path, s.Run); w != nil {
				ws = append(ws, *w)
			}
		}
	}
	return ws
}

// lintAndChain warns when a single RUN chains commands with `&&` or `;`,
// except for the canonical apt/apk update+install cache-bust idiom. Only
// the first line is inspected — multiline scripts are out of scope.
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

// sortedScriptNames returns the script-map keys in deterministic order so
// validation/lint output is stable regardless of map iteration order.
func sortedScriptNames(m map[string]Script) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// sortedMapKeys returns the keys of a string-string map in deterministic
// order.
func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
