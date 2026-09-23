package plan

import (
	"context"
	"fmt"
	"sort"
	"strings"

	environments "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/phases"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.Services) == 0 {
		return Response{}, fmt.Errorf("plan environments: at least one service is required")
	}

	workspaces := make([]proclib.Workspace, 0, len(cmd.Services))
	for i, svc := range cmd.Services {
		res, err := u.parser.Parse(ctx, []byte(svc.Naokifile))
		if err != nil {
			return Response{}, fmt.Errorf("service[%d]: %w", i, err)
		}
		// Planning an invalid NAOKIFILE would produce wiring for something that
		// can never boot. `lint` reports; `plan` refuses.
		if err := naokifile.Validate(res.Naokifile); err != nil {
			return Response{}, fmt.Errorf("service[%d]: %w", i, err)
		}
		name := strings.TrimSpace(svc.Name)
		workspaces = append(workspaces, proclib.Workspace{
			ShortName: name,
			Name:      name,
			Owner:     localOwner,
			Naoki:     res.Naokifile,
		})
	}

	group, err := phases.Resolve(workspaces, phases.ResolveOptions{
		EnvironmentDomain: cmd.EnvironmentDomain,
		PublicBaseURL:     cmd.PublicBaseURL,
		Target:            cmd.Target,
		LocalProxy:        cmd.Proxy,
	})
	if err != nil {
		return Response{}, err
	}

	nkiFlat := group.NKI.Flatten()
	if nkiFlat == nil {
		nkiFlat = map[string]string{}
	}

	services := make([]ServicePlan, 0)
	for _, ws := range workspaces {
		slugs, err := environments.DeclaredNkiServiceSlugs(environments.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		if err != nil {
			return Response{}, err
		}
		env := fileEnv(ws.Naoki)
		for k, v := range cmd.Variables {
			env[k] = v
		}
		for k, v := range group.Peers {
			env[k] = v
		}
		environments.ApplyNkiEnv(env, group.NKI)

		for _, slug := range slugs {
			binding := group.Bindings[slug]
			containerPort := binding.ListenPort
			if containerPort <= 0 && len(binding.PortSpec) > 0 {
				containerPort = int(binding.PortSpec[0].ContainerPort)
			}
			routed := binding.RouteID != ""

			services = append(services, ServicePlan{
				Slug:          slug,
				ShortName:     ws.ShortName,
				Routed:        routed,
				ContainerPort: containerPort,
				RouteID:       binding.RouteID,
				PublicURL:     publicURL(slug, binding.RouteID, routed, cmd),
				Env:           env,
			})
		}
	}
	sort.Slice(services, func(i, j int) bool { return services[i].Slug < services[j].Slug })

	return Response{Services: services, NKI: nkiFlat, Peers: group.Peers, Group: group}, nil
}

// localOwner stands in for the VCS owner on a local run. Service slugs derive
// from the NAOKIFILE, not the owner, so the value only has to be stable.
const localOwner = "local"

func publicURL(slug, routeID string, routed bool, cmd Command) string {
	if !routed {
		return ""
	}
	// Behind a local proxy the hostname is the slug, matching what phases.Resolve
	// puts in the services' own NKI variables. See the comment in phases.endpoints
	// for why the RouteID is not the host here.
	if cmd.Proxy != nil && strings.TrimSpace(cmd.Proxy.Host) != "" && cmd.Proxy.Port > 0 {
		return fmt.Sprintf("http://%s.%s:%d", slug, strings.TrimSpace(cmd.Proxy.Host), cmd.Proxy.Port)
	}
	if cmd.EnvironmentDomain == "" && cmd.PublicBaseURL == "" {
		return ""
	}
	return environments.PublicURL(routeID, cmd.EnvironmentDomain, cmd.PublicBaseURL)
}

// fileEnv merges the NAOKIFILE's own declared variables, image scope first so
// workflow scope wins on conflict — the same precedence the platform applies.
func fileEnv(n naokifile.Naokifile) map[string]string {
	out := map[string]string{}
	for k, v := range n.MergedImageEnvironment().Variables {
		out[k] = v
	}
	for k, v := range n.MergedWorkflowsEnvironment().Variables {
		out[k] = v
	}
	return out
}
