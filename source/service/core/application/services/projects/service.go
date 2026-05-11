package projects

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

// Service is the projects module contract.
type Service interface {
	// AggregateDeclared returns the declared-vs-configured env/secret view
	// across every repo linked to the project.
	AggregateDeclared(ctx context.Context, orgID, projectID string) (*DeclaredView, error)

	// ResolveRuntime materializes the WORKFLOWS.RUNTIME contract into a
	// concrete set of env/secret values for one job execution.
	ResolveRuntime(ctx context.Context, in ResolveRuntimeInput) (*ResolvedRuntime, error)
}

type service struct {
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
	files    output.NaokifileRepository
	parser   output.NaokifileParser
	envs     output.ProjectEnvRepository
	vault    output.ProjectSecretVault // nil-safe for ResolveRuntime; AggregateDeclared requires it
}

var _ Service = (*service)(nil)

// NewService constructs the projects service. vault may be nil — in that
// case ResolveRuntime treats every declared secret as unresolved.
func NewService(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	files output.NaokifileRepository,
	parser output.NaokifileParser,
	envs output.ProjectEnvRepository,
	vault output.ProjectSecretVault,
) Service {
	return &service{projects: projects, links: links, files: files, parser: parser, envs: envs, vault: vault}
}

func (s *service) AggregateDeclared(ctx context.Context, orgID, projectID string) (*DeclaredView, error) {
	p, err := s.projects.GetByID(ctx, orgID, projectID)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, projectID)
	}

	links, err := s.links.ListByProjectWithRepo(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list repo links: %w", err)
	}

	type envAgg struct {
		def     string
		repoIDs map[string]struct{}
	}
	type secretAgg struct {
		ref     string
		repoIDs map[string]struct{}
	}
	envByName := map[string]*envAgg{}
	secretByName := map[string]*secretAgg{}

	for _, l := range links {
		repoID := l.Repository.ID
		vf, err := s.files.GetByRepoID(ctx, repoID)
		if err != nil {
			if errors.Is(err, output.ErrNaokifileNotFound) {
				continue
			}
			return nil, fmt.Errorf("load virtual naokifile %s: %w", repoID, err)
		}
		if vf.SupersededAt != nil {
			continue
		}
		parsed, err := s.parser.Parse(ctx, vf.Content)
		if err != nil {
			continue
		}
		for name, def := range parsed.Naokifile.Workflows.Runtime.Envs {
			a, ok := envByName[name]
			if !ok {
				a = &envAgg{def: def, repoIDs: map[string]struct{}{}}
				envByName[name] = a
			}
			a.repoIDs[repoID] = struct{}{}
		}
		for name, ref := range parsed.Naokifile.Workflows.Runtime.Secrets {
			a, ok := secretByName[name]
			if !ok {
				a = &secretAgg{ref: ref, repoIDs: map[string]struct{}{}}
				secretByName[name] = a
			}
			a.repoIDs[repoID] = struct{}{}
		}
	}

	configuredEnvRows, err := s.envs.ListByProject(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list project envs: %w", err)
	}
	configuredEnvs := make(map[string]struct{}, len(configuredEnvRows))
	configuredEnvNames := make([]string, 0, len(configuredEnvRows))
	for _, e := range configuredEnvRows {
		configuredEnvs[e.Name] = struct{}{}
		configuredEnvNames = append(configuredEnvNames, e.Name)
	}
	sort.Strings(configuredEnvNames)

	configuredSecretRows, err := s.vault.ListMetadata(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list project secrets: %w", err)
	}
	configuredSecrets := make(map[string]struct{}, len(configuredSecretRows))
	configuredSecretNames := make([]string, 0, len(configuredSecretRows))
	for _, sc := range configuredSecretRows {
		configuredSecrets[sc.Name] = struct{}{}
		configuredSecretNames = append(configuredSecretNames, sc.Name)
	}
	sort.Strings(configuredSecretNames)

	envs := make([]EnvRequirement, 0, len(envByName))
	var missingEnvs []string
	for _, name := range sortedKeys(envByName) {
		a := envByName[name]
		envs = append(envs, EnvRequirement{
			Name:       name,
			Default:    a.def,
			DeclaredBy: sortedSet(a.repoIDs),
		})
		if _, ok := configuredEnvs[name]; !ok {
			missingEnvs = append(missingEnvs, name)
		}
	}

	secrets := make([]SecretRequirement, 0, len(secretByName))
	var missingSecrets []string
	for _, name := range sortedKeys(secretByName) {
		a := secretByName[name]
		secrets = append(secrets, SecretRequirement{
			Name:       name,
			Reference:  a.ref,
			DeclaredBy: sortedSet(a.repoIDs),
		})
		if _, ok := configuredSecrets[name]; !ok {
			missingSecrets = append(missingSecrets, name)
		}
	}

	return &DeclaredView{
		Envs:              envs,
		Secrets:           secrets,
		ConfiguredEnvs:    configuredEnvNames,
		ConfiguredSecrets: configuredSecretNames,
		MissingEnvs:       missingEnvs,
		MissingSecrets:    missingSecrets,
	}, nil
}

func (s *service) ResolveRuntime(ctx context.Context, in ResolveRuntimeInput) (*ResolvedRuntime, error) {
	if in.ProjectID == "" {
		return nil, fmt.Errorf("resolve_runtime_env: project_id is required")
	}

	refs := uniqueSortedValues(in.Runtime.Secrets)
	var (
		resolved map[string]string
		missing  []string
	)
	if len(refs) > 0 {
		if s.vault == nil {
			missing = refs
		} else {
			res, err := s.vault.Resolve(ctx, in.ProjectID, refs)
			if err != nil {
				return nil, fmt.Errorf("resolve_runtime_env: vault: %w", err)
			}
			resolved = res.Values
			missing = res.Missing
		}
	}

	secretValues := make(map[string]string, len(in.Runtime.Secrets))
	missingSet := make(map[string]struct{}, len(missing))
	for _, ref := range missing {
		missingSet[ref] = struct{}{}
	}
	var unresolvedNames []string
	for name, ref := range in.Runtime.Secrets {
		if _, gone := missingSet[ref]; gone {
			unresolvedNames = append(unresolvedNames, name)
			continue
		}
		if v, ok := resolved[ref]; ok {
			secretValues[name] = v
		}
	}
	sort.Strings(unresolvedNames)

	envValues := make(map[string]string, len(in.Runtime.Envs))
	var unbound []string
	unboundSet := map[string]struct{}{}
	for _, name := range sortedKeys(in.Runtime.Envs) {
		raw := in.Runtime.Envs[name]
		val, gaps := interpolate(raw, []map[string]string{
			in.PerJobOverrides,
			in.Image.Envs,
			secretValues,
		})
		if v, ok := in.PerJobOverrides[name]; ok {
			val = v
			gaps = nil
		}
		envValues[name] = val
		for _, g := range gaps {
			if _, dup := unboundSet[g]; !dup {
				unboundSet[g] = struct{}{}
				unbound = append(unbound, g)
			}
		}
	}
	for k, v := range in.PerJobOverrides {
		if _, declared := envValues[k]; !declared {
			envValues[k] = v
		}
	}
	sort.Strings(unbound)

	return &ResolvedRuntime{
		EnvValues:      envValues,
		SecretValues:   secretValues,
		UnboundEnvVars: unbound,
		UnresolvedRefs: unresolvedNames,
	}, nil
}

// helpers shared by both methods

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedSet(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func interpolate(raw string, scopes []map[string]string) (string, []string) {
	var b strings.Builder
	var gaps []string
	for i := 0; i < len(raw); {
		if raw[i] == '$' && i+1 < len(raw) && raw[i+1] == '{' {
			end := strings.IndexByte(raw[i+2:], '}')
			if end < 0 {
				b.WriteString(raw[i:])
				break
			}
			expr := raw[i+2 : i+2+end]
			i = i + 2 + end + 1

			name, def, hasDef := parseToken(expr)
			if name == "" {
				b.WriteString("${")
				b.WriteString(expr)
				b.WriteString("}")
				continue
			}
			if v, ok := lookup(scopes, name); ok {
				b.WriteString(v)
				continue
			}
			if hasDef {
				b.WriteString(def)
				continue
			}
			gaps = append(gaps, name)
		} else {
			b.WriteByte(raw[i])
			i++
		}
	}
	return b.String(), gaps
}

func parseToken(expr string) (name, def string, hasDef bool) {
	if idx := strings.Index(expr, ":-"); idx >= 0 {
		return expr[:idx], expr[idx+2:], true
	}
	if !isIdentifier(expr) {
		return "", "", false
	}
	return expr, "", false
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func lookup(scopes []map[string]string, name string) (string, bool) {
	for _, s := range scopes {
		if v, ok := s[name]; ok {
			return v, true
		}
	}
	return "", false
}

func uniqueSortedValues(m map[string]string) []string {
	seen := make(map[string]struct{}, len(m))
	out := make([]string, 0, len(m))
	for _, v := range m {
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
