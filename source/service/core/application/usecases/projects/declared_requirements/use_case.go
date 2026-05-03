// Package declared_requirements aggregates the
// WORKFLOWS.RUNTIME.ENVS / WORKFLOWS.RUNTIME.SECRETS declarations
// across every repo linked to a project, intersects them with the
// project's configured envs and vault entries, and returns both the
// declared-by reverse index and the set difference.
//
// Source of truth for declarations: the latest non-superseded
// virtual_naokifiles row per repository. Once a real committed
// NAOKIFILE blob takes over, the virtual row is marked superseded and
// excluded from this view — the next per-repo evaluation will create
// a fresh virtual row reflecting committed reality.
package declared_requirements

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
	files    output.NaokifileRepository
	parser   output.NaokifileParser
	envs     output.ProjectEnvRepository
	vault    output.ProjectSecretVault
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	files output.NaokifileRepository,
	parser output.NaokifileParser,
	envs output.ProjectEnvRepository,
	vault output.ProjectSecretVault,
) *UseCase {
	return &UseCase{projects: projects, links: links, files: files, parser: parser, envs: envs, vault: vault}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)
	}

	links, err := u.links.ListByProjectWithRepo(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list repo links: %w", err)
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
		vf, err := u.files.GetByRepoID(ctx, repoID)
		if err != nil {
			if errors.Is(err, output.ErrNaokifileNotFound) {
				continue
			}
			return Response{}, fmt.Errorf("load virtual naokifile %s: %w", repoID, err)
		}
		if vf.SupersededAt != nil {
			continue
		}
		parsed, err := u.parser.Parse(ctx, vf.Content)
		if err != nil {
			// Skip unparseable drafts — they're already surfaced by
			// the evaluation status; declared-requirements just
			// reports what is currently declared cleanly.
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

	configuredEnvRows, err := u.envs.ListByProject(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list project envs: %w", err)
	}
	configuredEnvs := make(map[string]struct{}, len(configuredEnvRows))
	configuredEnvNames := make([]string, 0, len(configuredEnvRows))
	for _, e := range configuredEnvRows {
		configuredEnvs[e.Name] = struct{}{}
		configuredEnvNames = append(configuredEnvNames, e.Name)
	}
	sort.Strings(configuredEnvNames)

	configuredSecretRows, err := u.vault.ListMetadata(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list project secrets: %w", err)
	}
	configuredSecrets := make(map[string]struct{}, len(configuredSecretRows))
	configuredSecretNames := make([]string, 0, len(configuredSecretRows))
	for _, s := range configuredSecretRows {
		configuredSecrets[s.Name] = struct{}{}
		configuredSecretNames = append(configuredSecretNames, s.Name)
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

	return Response{
		Envs:              envs,
		Secrets:           secrets,
		ConfiguredEnvs:    configuredEnvNames,
		ConfiguredSecrets: configuredSecretNames,
		MissingEnvs:       missingEnvs,
		MissingSecrets:    missingSecrets,
	}, nil
}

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
