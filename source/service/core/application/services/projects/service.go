package projects

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Service is the projects module contract.
type Service interface {
	// AggregateDeclared returns the declared-vs-configured env/secret view
	// across every repo linked to the project.
	AggregateDeclared(ctx context.Context, orgID, projectID string) (*DeclaredView, error)

	// ResolveRuntime materializes WORKFLOWS.ENVIRONMENT.VARIABLES and project
	// vault secrets into concrete env/secret values for one job execution.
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

// vault may be nil — in that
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
	p, err := s.projects.GetByID(ctx, projectID)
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
	envByName := map[string]*envAgg{}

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
		for name, def := range parsed.Naokifile.Workflows.Environment.Variables {
			a, ok := envByName[name]
			if !ok {
				a = &envAgg{def: def, repoIDs: map[string]struct{}{}}
				envByName[name] = a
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

	var secrets []SecretRequirement
	var missingSecrets []string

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

	secretRefs := in.SecretRefs
	if secretRefs == nil && s.vault != nil {
		rows, err := s.vault.ListMetadata(ctx, in.ProjectID)
		if err != nil {
			return nil, fmt.Errorf("resolve_runtime_env: list secrets: %w", err)
		}
		secretRefs = make(map[string]string, len(rows))
		for _, row := range rows {
			secretRefs[row.Name] = row.Reference
		}
	}

	refs := uniqueSortedValues(secretRefs)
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

	secretValues := make(map[string]string, len(secretRefs))
	missingSet := make(map[string]struct{}, len(missing))
	for _, ref := range missing {
		missingSet[ref] = struct{}{}
	}
	var unresolvedNames []string
	for name, ref := range secretRefs {
		if _, gone := missingSet[ref]; gone {
			unresolvedNames = append(unresolvedNames, name)
			continue
		}
		if v, ok := resolved[ref]; ok {
			secretValues[name] = v
		}
	}
	sort.Strings(unresolvedNames)

	envValues := make(map[string]string, len(in.WorkflowsEnv.Variables))
	var unbound []string
	unboundSet := map[string]struct{}{}
	imageVars := in.ImageEnv.Variables
	for _, name := range sortedKeys(in.WorkflowsEnv.Variables) {
		raw := in.WorkflowsEnv.Variables[name]
		val, gaps := naokifile.Interpolate(raw, []map[string]string{
			in.PerJobOverrides,
			in.WorkflowsEnv.Variables,
			imageVars,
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
