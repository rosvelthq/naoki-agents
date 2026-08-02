package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	envplan "naokiagents/service/core/application/usecases/workspace/capabilities/environments/plan"
)

type planResult struct {
	Services []servicePlan     `json:"services"`
	NKI      map[string]string `json:"nki"`
	Peers    map[string]string `json:"peers"`
}

type servicePlan struct {
	Slug          string            `json:"slug"`
	Path          string            `json:"path"`
	ShortName     string            `json:"shortName"`
	Routed        bool              `json:"routed"`
	ContainerPort int               `json:"containerPort,omitempty"`
	RouteID       string            `json:"routeId,omitempty"`
	PublicURL     string            `json:"publicUrl,omitempty"`
	Env           map[string]string `json:"env"`
}

func runPlan(_ invocation, args []string) error {
	gf, rest, err := parseGroupFlags(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown plan flag %q", rest[0])}
	}
	res, _, err := buildPlanParts(gf)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func absOrSelf(path string) string {
	if path == "-" {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// buildPlanParts hands the already-resolved services to the plan use case and
// renders what comes back. Everything that survives here is presentation:
// settling the proxy port, and shaping JSON for humans.
func buildPlanParts(gf groupFlags) (planResult, envplan.Response, error) {
	services := make([]envplan.Service, 0, len(gf.services))
	for _, spec := range gf.services {
		services = append(services, envplan.Service{
			Naokifile: spec.text,
			Name:      spec.name,
		})
	}

	res, err := planUseCase().Execute(context.Background(), envplan.Command{
		Services:  services,
		Variables: gf.variables,
		Target:    gf.tier,
		Proxy:     gf.proxy,
	})
	if err != nil {
		return planResult{}, envplan.Response{}, err
	}

	out := planResult{NKI: res.NKI, Peers: res.Peers}
	for _, s := range res.Services {
		out.Services = append(out.Services, servicePlan{
			Slug:          s.Slug,
			Path:          planPath(gf.services, s.ShortName),
			ShortName:     s.ShortName,
			Routed:        s.Routed,
			ContainerPort: s.ContainerPort,
			RouteID:       s.RouteID,
			PublicURL:     s.PublicURL,
			Env:           s.Env,
		})
	}
	return out, res, nil
}

// planPath names where a service came from. The use case sorts its output by
// slug, so the index no longer lines up with argv and the short name is what
// links the two back together.
func planPath(specs []serviceSpec, shortName string) string {
	for _, spec := range specs {
		if spec.name != shortName {
			continue
		}
		if spec.bound() {
			return spec.workdir
		}
		return spec.repo.url
	}
	return ""
}
