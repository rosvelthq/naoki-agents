package projects

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"sort"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/declare"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

// Service is the projects module contract.
type Service interface {
	// AggregateDeclared returns the declared-vs-configured env view
	// across every repo linked to the project. When ticketID is non-empty,
	// contract files are also read from that ticket's exec branch and unioned.
	AggregateDeclared(ctx context.Context, orgID, projectID, ticketID string) (*DeclaredView, error)

	// ResolveRuntime materializes WORKFLOWS.ENVIRONMENT.VARIABLES and
	// configured project variables into concrete values for one execution.
	ResolveRuntime(ctx context.Context, in ResolveRuntimeInput) (*ResolvedRuntime, error)
}

type service struct {
	projects     output.ProjectRepository
	links        output.VCSRepositoryLinkRepository
	files        output.NaokifileRepository
	parser       output.NaokifileParser
	vars         output.VariableRepository
	vcs          output.VCSProviderRegistry
	integrations interfaces.SupabaseIntegrationService
	resources    output.IntegrationResourceRepository
	organization input.CurrentOrganization
}

func WithIntegrations(base Service, integrations interfaces.SupabaseIntegrationService, resources output.IntegrationResourceRepository, organization input.CurrentOrganization) Service {
	if concrete, ok := base.(*service); ok {
		concrete.integrations = integrations
		concrete.resources = resources
		concrete.organization = organization
	}
	return base
}

var _ Service = (*service)(nil)

type declaredEnvAgg struct {
	def     string
	repoIDs map[string]struct{}
}

func NewService(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	files output.NaokifileRepository,
	parser output.NaokifileParser,
	vars output.VariableRepository,
	vcs output.VCSProviderRegistry,
) Service {
	return &service{projects: projects, links: links, files: files, parser: parser, vars: vars, vcs: vcs}
}

func (s *service) AggregateDeclared(ctx context.Context, orgID, projectID, ticketID string) (*DeclaredView, error) {
	p, err := s.projects.GetByID(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("%w: %s", project.ErrNotFound, projectID)
	}

	links, err := s.links.ListByProjectWithRepo(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list repo links: %w", err)
	}

	envByName := map[string]*declaredEnvAgg{}

	for _, l := range links {
		repoID := l.Repository.ID
		keys, defs, err := s.declaredFromNaokifile(ctx, repoID)
		if err != nil {
			return nil, err
		}
		if len(keys) > 0 {
			mergeDeclared(envByName, repoID, keys, defs)
		}
		repo := l.Repository
		if repo.DefaultBranch == "" {
			repo.DefaultBranch = l.Link.DefaultBranch
		}
		refs := []string{repo.DefaultBranch}
		if ticketID != "" {
			if b := execbranch.Name(ticketID); b != "" && b != repo.DefaultBranch {
				refs = append(refs, b)
			}
		}
		for _, ref := range refs {
			if keys, defs := s.declaredFromRepoTree(ctx, repo, ref); len(keys) > 0 {
				mergeDeclared(envByName, repoID, keys, defs)
			}
		}
	}

	configuredByRepo := map[string]map[string]struct{}{}
	configuredEnvs := map[string]struct{}{}
	configuredSecrets := map[string]struct{}{}
	for _, l := range links {
		repoID := l.Repository.ID
		rows, err := s.vars.ListByRepo(ctx, p.ID, repoID)
		if err != nil {
			return nil, fmt.Errorf("list variables for repo %s: %w", repoID, err)
		}
		byName := map[string]struct{}{}
		for _, v := range rows {
			byName[v.Name] = struct{}{}
			configuredEnvs[v.Name] = struct{}{}
			if v.Sensitive {
				configuredSecrets[v.Name] = struct{}{}
			}
		}
		configuredByRepo[repoID] = byName
	}

	envs := make([]EnvRequirement, 0, len(envByName))
	missingSet := map[string]struct{}{}
	for _, name := range sortedKeys(envByName) {
		a := envByName[name]
		envs = append(envs, EnvRequirement{
			Name:       name,
			Default:    a.def,
			DeclaredBy: sortedKeys(a.repoIDs),
		})
		for repoID := range a.repoIDs {
			if _, ok := configuredByRepo[repoID][name]; !ok {
				missingSet[name] = struct{}{}
				break
			}
		}
	}

	return &DeclaredView{
		Envs:              envs,
		ConfiguredEnvs:    sortedKeys(configuredEnvs),
		ConfiguredSecrets: sortedKeys(configuredSecrets),
		MissingEnvs:       sortedKeys(missingSet),
	}, nil
}

func mergeDeclared(
	envByName map[string]*declaredEnvAgg,
	repoID string,
	keys []declare.Key,
	defs map[string]string,
) {
	for _, k := range keys {
		a, ok := envByName[k.Name]
		if !ok {
			a = &declaredEnvAgg{repoIDs: map[string]struct{}{}}
			if defs != nil {
				a.def = defs[k.Name]
			}
			envByName[k.Name] = a
		} else if a.def == "" && defs != nil {
			a.def = defs[k.Name]
		}
		a.repoIDs[repoID] = struct{}{}
	}
}

func (s *service) declaredFromNaokifile(ctx context.Context, repoID string) ([]declare.Key, map[string]string, error) {
	vf, err := s.files.GetByRepoID(ctx, repoID)
	if err != nil {
		if errors.Is(err, output.ErrNaokifileNotFound) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("load virtual naokifile %s: %w", repoID, err)
	}
	if vf.SupersededAt != nil {
		return nil, nil, nil
	}
	parsed, err := s.parser.Parse(ctx, vf.Content)
	if err != nil {
		return nil, nil, nil
	}
	keys, defs := keysFromNaokifileVars(parsed.Naokifile.Workflows.Environment.Variables, ".")
	return keys, defs, nil
}

func keysFromNaokifileVars(vars map[string]string, appPath string) ([]declare.Key, map[string]string) {
	if len(vars) == 0 {
		return nil, nil
	}
	if appPath == "" {
		appPath = "."
	}
	keys := make([]declare.Key, 0, len(vars))
	defs := make(map[string]string, len(vars))
	for name, def := range vars {
		defs[name] = def
		keys = append(keys, declare.Key{
			Name:    name,
			AppPath: appPath,
			Source:  "naokifile",
			Tier:    1,
		})
	}
	return keys, defs
}

// declaredFromRepoTree walks one git ref and unions keys from dotenv-family
// contracts and NAOKIFILE WORKFLOWS.ENVIRONMENT.VARIABLES wherever they live.
func (s *service) declaredFromRepoTree(ctx context.Context, repo vcs.Repository, ref string) ([]declare.Key, map[string]string) {
	if s.vcs == nil || ref == "" {
		return nil, nil
	}
	instID := repo.InstallationRID
	if instID == "" || repo.FullName == "" {
		return nil, nil
	}
	provider, err := s.vcs.ForInstallation(ctx, instID)
	if err != nil {
		return nil, nil
	}
	owner, name, err := execbranch.SplitFullName(repo.FullName)
	if err != nil {
		return nil, nil
	}
	tree, err := provider.ListTree(ctx, owner, name, ref, "", true)
	if err != nil {
		// Best-effort: missing branch / VCS errors must not fail the checklist.
		return nil, nil
	}
	paths := make([]string, 0, len(tree))
	for _, e := range tree {
		if e.Type != "" && e.Type != "blob" {
			continue
		}
		paths = append(paths, e.Path)
	}

	var out []declare.Key
	defs := map[string]string{}
	for _, c := range declare.DiscoverDotenvContracts(paths) {
		body, err := provider.GetFileContent(ctx, owner, name, ref, c.Path)
		if err != nil {
			continue
		}
		out = append(out, declare.ParseDotenvContractBody(c, string(body))...)
	}
	if s.parser != nil {
		for _, p := range declare.DiscoverNaokifilePaths(paths) {
			body, err := provider.GetFileContent(ctx, owner, name, ref, p)
			if err != nil {
				continue
			}
			parsed, err := s.parser.Parse(ctx, body)
			if err != nil {
				continue
			}
			appPath := path.Dir(p)
			if appPath == "" || appPath == "." {
				appPath = "."
			}
			keys, fileDefs := keysFromNaokifileVars(parsed.Naokifile.Workflows.Environment.Variables, appPath)
			out = append(out, keys...)
			for k, v := range fileDefs {
				if defs[k] == "" {
					defs[k] = v
				}
			}
		}
	}
	return out, defs
}

func (s *service) ResolveRuntime(ctx context.Context, in ResolveRuntimeInput) (*ResolvedRuntime, error) {
	if in.ProjectID == "" {
		return nil, fmt.Errorf("resolve_runtime_env: project_id is required")
	}

	inject := map[string]string{}
	var integrationWarnings []IntegrationWarning
	var unresolved []string
	if in.RepositoryID != "" && s.vars != nil {
		target := in.ValueTarget
		if target == "" {
			target = variable.ValueTargetDevelopment
		}
		if plans, ok := s.vars.(output.VariablePlanRepository); ok && s.integrations != nil {
			plan, err := plans.ResolveVariablePlan(ctx, in.ProjectID, in.RepositoryID, target, in.TicketID)
			if err != nil {
				return nil, fmt.Errorf("resolve_runtime_env: variable plan: %w", err)
			}
			for _, configured := range plan.Variables {
				if configured.SourceKind != variable.SourceKindIntegrationTemplate {
					inject[configured.Name] = configured.Value
					continue
				}
				scope := map[string]string{}
				var refs []string
				for _, ref := range configured.IntegrationReferences {
					resolved, err := s.integrations.ResolveOutput(ctx, s.organization.ID(), in.ProjectID, in.TicketID, ref)
					if err != nil {
						return nil, fmt.Errorf("resolve integration output %s.%s: %w", ref.ResourceSlug, ref.OutputKey, err)
					}
					canonical, _ := integration.CanonicalName(ref.ResourceSlug, ref.OutputKey)
					if resolved.Value != "" {
						scope[canonical] = resolved.Value
					}
					refs = append(refs, "int."+ref.ResourceSlug+"."+ref.OutputKey)
					if resolved.Warning != "" {
						integrationWarnings = append(integrationWarnings, IntegrationWarning{Reference: "int." + ref.ResourceSlug + "." + ref.OutputKey, Code: resolved.Warning})
					}
				}
				flattened, err := integrationrefs.Flatten(configured.Value)
				if err != nil {
					return nil, err
				}
				value, _ := naokifile.Interpolate(flattened, []map[string]string{scope})
				for _, ref := range configured.IntegrationReferences {
					canonical, _ := integration.CanonicalName(ref.ResourceSlug, ref.OutputKey)
					value = strings.ReplaceAll(value, "$"+canonical, scope[canonical])
				}
				inject[configured.Name] = value
				unresolved = appendTicketUnresolved(unresolved, in.TicketID, value, refs)
			}
		} else {
			m, err := s.vars.ResolveInjectMap(ctx, in.ProjectID, in.RepositoryID, target, in.TicketID)
			if err != nil {
				return nil, fmt.Errorf("resolve_runtime_env: inject map: %w", err)
			}
			inject = m
		}
	}

	overrides := map[string]string{}
	for k, v := range inject {
		overrides[k] = v
	}
	for k, v := range in.PerJobOverrides {
		overrides[k] = v
	}

	envValues := make(map[string]string, len(in.WorkflowsEnv.Variables))
	var unbound []string
	unboundSet := map[string]struct{}{}
	imageVars := in.ImageEnv.Variables
	for _, name := range sortedKeys(in.WorkflowsEnv.Variables) {
		raw := in.WorkflowsEnv.Variables[name]
		if s.integrations != nil && s.resources != nil {
			parsed, err := integrationrefs.ParseTemplate(raw)
			if err != nil {
				return nil, fmt.Errorf("resolve integration sugar in %s: %w", name, err)
			}
			canonicalScope := map[string]string{}
			requestedCanonical := make([]string, 0, len(parsed))
			requestedRefs := make([]string, 0, len(parsed))
			for _, declared := range parsed {
				resource, err := s.resources.GetIntegrationResourceBySlug(ctx, s.organization.ID(), in.ProjectID, declared.Slug)
				if err != nil {
					return nil, err
				}
				if resource == nil {
					integrationWarnings = append(integrationWarnings, IntegrationWarning{Reference: "int." + declared.Slug + "." + declared.OutputKey, Code: "resource_missing"})
					requestedRefs = append(requestedRefs, "int."+declared.Slug+"."+declared.OutputKey)
					continue
				}
				descriptor, ok := integrationrefs.Descriptor(resource.Provider, declared.OutputKey)
				if !ok {
					return nil, fmt.Errorf("integration %s does not expose %s", declared.Slug, declared.OutputKey)
				}
				resolved, err := s.integrations.ResolveOutput(ctx, s.organization.ID(), in.ProjectID, in.TicketID, integration.Reference{ResourceID: resource.ID, ResourceSlug: resource.Slug, Provider: resource.Provider, OutputKey: declared.OutputKey, Sensitive: descriptor.Sensitive})
				if err != nil {
					return nil, err
				}
				canonical, _ := integration.CanonicalName(resource.Slug, declared.OutputKey)
				requestedCanonical = append(requestedCanonical, canonical)
				requestedRefs = append(requestedRefs, "int."+declared.Slug+"."+declared.OutputKey)
				if resolved.Value != "" {
					canonicalScope[canonical] = resolved.Value
				}
				if resolved.Warning != "" {
					integrationWarnings = append(integrationWarnings, IntegrationWarning{Reference: "int." + declared.Slug + "." + declared.OutputKey, Code: resolved.Warning})
				}
			}
			if len(parsed) > 0 {
				raw, err = integrationrefs.Flatten(raw)
				if err != nil {
					return nil, err
				}
				value, _ := naokifile.Interpolate(raw, []map[string]string{canonicalScope})
				for _, canonical := range requestedCanonical {
					value = strings.ReplaceAll(value, "$"+canonical, canonicalScope[canonical])
				}
				raw = value
				unresolved = appendTicketUnresolved(unresolved, in.TicketID, raw, requestedRefs)
			}
		}
		val, gaps := naokifile.Interpolate(raw, []map[string]string{
			overrides,
			in.WorkflowsEnv.Variables,
			imageVars,
		})
		if v, ok := overrides[name]; ok {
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
	for k, v := range overrides {
		if _, declared := envValues[k]; !declared {
			envValues[k] = v
		}
	}
	if s.integrations != nil && s.resources != nil {
		seen := map[string]struct{}{}
		for _, template := range in.IntegrationTemplates {
			parsed, err := integrationrefs.ParseTemplate(template)
			if err != nil {
				return nil, fmt.Errorf("resolve integration sugar in workflow script: %w", err)
			}
			for _, declared := range parsed {
				requested := declared.Slug + "." + declared.OutputKey
				if _, duplicate := seen[requested]; duplicate {
					continue
				}
				seen[requested] = struct{}{}
				canonical, err := integration.CanonicalName(declared.Slug, declared.OutputKey)
				if err != nil {
					return nil, err
				}
				resource, err := s.resources.GetIntegrationResourceBySlug(ctx, s.organization.ID(), in.ProjectID, declared.Slug)
				if err != nil {
					return nil, err
				}
				if resource == nil {
					envValues[canonical] = ""
					integrationWarnings = append(integrationWarnings, IntegrationWarning{Reference: "int." + requested, Code: "resource_missing"})
					unresolved = appendTicketUnresolved(unresolved, in.TicketID, "", []string{"int." + requested})
					continue
				}
				descriptor, ok := integrationrefs.Descriptor(resource.Provider, declared.OutputKey)
				if !ok {
					return nil, fmt.Errorf("integration %s does not expose %s", declared.Slug, declared.OutputKey)
				}
				resolved, err := s.integrations.ResolveOutput(ctx, s.organization.ID(), in.ProjectID, in.TicketID, integration.Reference{
					ResourceID: resource.ID, ResourceSlug: resource.Slug, Provider: resource.Provider,
					OutputKey: declared.OutputKey, Sensitive: descriptor.Sensitive,
				})
				if err != nil {
					return nil, err
				}
				if descriptor.Sensitive {
					inject[canonical] = resolved.Value
				} else {
					envValues[canonical] = resolved.Value
				}
				if resolved.Warning != "" {
					integrationWarnings = append(integrationWarnings, IntegrationWarning{Reference: "int." + requested, Code: resolved.Warning})
				}
				unresolved = appendTicketUnresolved(unresolved, in.TicketID, resolved.Value, []string{"int." + requested})
			}
		}
	}
	sort.Strings(unbound)
	sort.Strings(unresolved)

	return &ResolvedRuntime{
		EnvValues:           envValues,
		SecretValues:        maps.Clone(inject),
		UnboundEnvVars:      unbound,
		UnresolvedRefs:      unresolved,
		IntegrationWarnings: integrationWarnings,
	}, nil
}

func appendTicketUnresolved(dst []string, ticketID, value string, refs []string) []string {
	if ticketID == "" || strings.TrimSpace(value) != "" || len(refs) == 0 {
		return dst
	}
	seen := make(map[string]struct{}, len(dst))
	for _, ref := range dst {
		seen[ref] = struct{}{}
	}
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		dst = append(dst, ref)
	}
	return dst
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
