package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	imagebuilderlocal "naokiagents/service/adapters/imagebuilder/localregistry"
	envlib "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/naokifile"
)

// upResult is what the contract promises back: which project was materialized,
// whether SETUP finished, and where the local proxy ended up listening.
type upResult struct {
	Project       string `json:"project"`
	SetupComplete bool   `json:"setupComplete"`
	Proxy         string `json:"proxy,omitempty"`
}

func runUp(inv invocation, args []string) error {
	if inv.target != "" {
		return usageError{msg: "-t selects one service; up materializes the whole group"}
	}
	gf, rest, err := parseGroupFlags(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown up flag %q", rest[0])}
	}

	plan, planRes, err := buildPlanParts(gf)
	if err != nil {
		return err
	}
	ctx := context.Background()
	project := projectName(inv.project)

	workspaces := make([]envlib.Service, len(planRes.Group.Workspaces))
	for i, ws := range planRes.Group.Workspaces {
		workspaces[i] = envlib.Service{ShortName: ws.ShortName, Naoki: ws.Naoki}
	}
	images, err := ensureImages(ctx, gf.services, workspaces)
	if err != nil {
		return err
	}

	composeFile, cleanup, err := tempComposeFile()
	if err != nil {
		return err
	}
	defer cleanup()

	services := map[string]composeService{}
	// clones maps slug → repo for the services whose tree is not on this machine.
	// The slug comes from the NAOKIFILE's TAG and the spec's name from the working
	// tree, and the two are free to differ — so the pairing has to be made here,
	// where both are in hand, rather than looked up by name later.
	clones := map[string]*repoSource{}
	for i, ws := range workspaces {
		spec := gf.services[i]
		slug := envlib.ServiceName(ws)
		svcPlan, ok := planServiceBySlug(plan, slug)
		if !ok {
			return fmt.Errorf("plan missing service %q", slug)
		}
		services[slug] = composeServiceFor(spec, ws, svcPlan, images[slug], project, gf.proxy != nil)
		if !spec.bound() {
			clones[slug] = spec.repo
		}
	}
	if gf.proxy != nil {
		services[proxySlug] = proxyService(plan, gf.proxy.Host, gf.proxy.Port)
	}

	if err := writeCompose(composeFile, project, services); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "compose project %s (%d services)\n", project, len(services))
	if err := runCompose(composeFile, project, "up", "-d", "--remove-orphans"); err != nil {
		return err
	}

	sess, err := loadProject(project)
	if err != nil {
		return err
	}
	if len(sess.Stopped) > 0 {
		return fmt.Errorf("containers stopped during startup: %s (left in place for debugging)", strings.Join(sess.Stopped, ", "))
	}

	for _, svc := range sess.Services {
		repo, ok := clones[svc.Slug]
		if !ok {
			continue
		}
		if err := cloneIntoService(svc, repo); err != nil {
			return err
		}
	}
	for _, svc := range sess.Services {
		// SETUP is optional, the same way it is when the platform boots a
		// workspace: a service whose image is already complete has nothing to
		// prepare, and that is not a reason to fail the group.
		script, ok, err := serviceScript(svc, "SETUP")
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := executeScript(ctx, serviceRunner(svc, "", nil), "SETUP", script, svc.Env); err != nil {
			return fmt.Errorf("%s SETUP: %w (containers remain up; use `docker logs` or `docker exec`)", svc.Slug, err)
		}
	}

	out := upResult{Project: project, SetupComplete: true}
	if gf.proxy != nil {
		out.Proxy = fmt.Sprintf("%s:%d", gf.proxy.Host, gf.proxy.Port)
	}
	fmt.Fprintln(os.Stderr, "up ok — SETUP complete, RUN not started")
	// Print where things ended up: a developer's next move is to open one of
	// these, and hunting for it in `docker ps` is not the experience.
	if gf.proxy != nil {
		fmt.Fprintf(os.Stderr, "  %-16s http://127.0.0.1:%d  (index — slug = nki.service.<slug>.port)\n", "apex", gf.proxy.Port)
	}
	for _, svc := range plan.Services {
		switch {
		case svc.PublicURL != "":
			fmt.Fprintf(os.Stderr, "  %-16s %s\n", svc.Slug, svc.PublicURL)
		case svc.ContainerPort > 0:
			live, err := sessionServiceBySlug(sess, svc.Slug)
			if err == nil && live.HostPort > 0 {
				fmt.Fprintf(os.Stderr, "  %-16s http://127.0.0.1:%d\n", svc.Slug, live.HostPort)
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

const proxySlug = "nkfile-proxy"

func composeServiceFor(spec serviceSpec, ws envlib.Service, svcPlan servicePlan, image, project string, proxied bool) composeService {
	workdir := containerWorkdir(ws.Naoki)
	service := composeService{
		Image:       image,
		Entrypoint:  []string{"/bin/sh", "-c"},
		Command:     []string{composeControlCommand},
		WorkingDir:  workdir,
		Environment: svcPlan.Env,
		Labels: map[string]string{
			// The container is the runtime state. Carrying the NAOKIFILE itself
			// means `exec` and `script run` need nothing from the filesystem —
			// which is what makes --text services work after `up` returns.
			labelNaokifile:     spec.text,
			labelProject:       project,
			labelService:       svcPlan.Slug,
			labelWorkdir:       workdir,
			labelRouteID:       svcPlan.RouteID,
			labelPublicURL:     svcPlan.PublicURL,
			labelContainerPort: strconv.Itoa(svcPlan.ContainerPort),
			labelRouted:        strconv.FormatBool(svcPlan.Routed),
		},
	}
	if aliases, err := envlib.DeclaredNkiServiceSlugs(ws); err == nil && len(aliases) > 0 {
		service.Networks = map[string]composeNetworkAttachment{
			"default": {Aliases: aliases},
		}
	}
	if spec.bound() {
		service.Volumes = []string{spec.workdir + ":" + workdir}
	}
	// Without a proxy each listen port needs a host publish. With one, the proxy
	// is the single door and reaches faces via network aliases.
	if !proxied {
		if ports, err := ws.Naoki.Image.ResolvedPorts(); err == nil {
			for _, p := range naokifile.UniquePublishPorts(ports) {
				if p.ContainerPort == 0 {
					continue
				}
				service.Ports = append(service.Ports, fmt.Sprintf("127.0.0.1::%d", p.ContainerPort))
			}
		} else if svcPlan.ContainerPort > 0 {
			service.Ports = []string{fmt.Sprintf("127.0.0.1::%d", svcPlan.ContainerPort)}
		}
	}
	return service
}

// containerWorkdir honors IMAGE.WORKDIR, which is also where the Dockerfile put
// it. /workspace is the fallback for a NAOKIFILE that declares none.
func containerWorkdir(n naokifile.Naokifile) string {
	if w := strings.TrimSpace(n.Image.Workdir); w != "" {
		return w
	}
	return "/workspace"
}

// cloneIntoService materializes a `repo` working tree the way the platform does:
// the clone runs inside the environment, not on the developer's machine. The
// host never holds the source, so nothing has to be copied in.
func cloneIntoService(svc sessionService, repo *repoSource) error {
	args := []string{"clone", "--depth=1"}
	if repo.branch != "" {
		args = append(args, "--branch", repo.branch)
	}
	args = append(args, repo.url, ".")
	fmt.Fprintf(os.Stderr, "%s clone %s\n", svc.Slug, repo.url)
	command := append([]string{"exec", "-w", svc.Workdir, svc.ContainerID, "git"}, args...)
	if err := runDocker(command...); err != nil {
		return fmt.Errorf("%s: clone %s: %w", svc.Slug, repo.url, err)
	}
	return nil
}

// ensureImages resolves every service to a runnable image, compiling the ones
// the daemon does not already have. Builds run concurrently because they are
// independent and a cold group is otherwise a long serial wait.
func ensureImages(ctx context.Context, specs []serviceSpec, workspaces []envlib.Service) (map[string]string, error) {
	refs := make([]string, len(workspaces))
	slugs := make([]string, len(workspaces))
	var pending []int
	for i, ws := range workspaces {
		slugs[i] = envlib.ServiceName(ws)
		ref, err := localBuildRef(naokifile.Fingerprint(ws.Naoki))
		if err != nil {
			return nil, err
		}
		if dockerImageExists(ref) {
			refs[i] = ref
			continue
		}
		pending = append(pending, i)
	}
	if len(pending) > 0 {
		builder, err := imagebuilderlocal.New(imagebuilderlocal.Config{
			RegistryHost: defaultRegistry(),
			PlainHTTP:    true,
		})
		if err != nil {
			return nil, err
		}
		var wg sync.WaitGroup
		var once sync.Once
		var buildErr error
		for _, i := range pending {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				fmt.Fprintf(os.Stderr, "build %s (%s)\n", slugs[i], specs[i].label)
				ref, err := buildLocalImage(ctx, builder, workspaces[i].Naoki)
				if err != nil {
					once.Do(func() { buildErr = fmt.Errorf("%s: %w", slugs[i], err) })
					return
				}
				refs[i] = ref
				fmt.Fprintf(os.Stderr, "built %s → %s\n", slugs[i], ref)
			}(i)
		}
		wg.Wait()
		if buildErr != nil {
			return nil, buildErr
		}
	}
	out := make(map[string]string, len(refs))
	for i, ref := range refs {
		out[slugs[i]] = ref
	}
	return out, nil
}

func dockerImageExists(ref string) bool {
	return exec.Command("docker", "image", "inspect", ref).Run() == nil
}

// buildLocalImage compiles IMAGE (BASE+BUILD+VERIFY) and returns the
// daemon-local tag. `up` always verifies: an image that fails its own VERIFY is
// not something to hand a developer and call started.
func buildLocalImage(ctx context.Context, builder *imagebuilderlocal.Builder, n naokifile.Naokifile) (string, error) {
	fp := naokifile.Fingerprint(n)
	digest, err := builder.Build(ctx, n.Image, fp)
	if err != nil {
		return "", fmt.Errorf("build: %w", err)
	}
	if err := builder.Verify(ctx, digest, n.Image.Verify); err != nil {
		return "", fmt.Errorf("verify: %w", err)
	}
	return localBuildRef(fp)
}

func localBuildRef(fingerprint string) (string, error) {
	fp := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fingerprint)), "sha256:")
	if len(fp) != 64 {
		return "", fmt.Errorf("invalid fingerprint length %d", len(fp))
	}
	for _, r := range fp {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return "", fmt.Errorf("invalid fingerprint hex")
		}
	}
	return "naoki-local-build:" + fp, nil
}

func planServiceBySlug(plan planResult, slug string) (servicePlan, bool) {
	for _, service := range plan.Services {
		if service.Slug == slug {
			return service, true
		}
	}
	return servicePlan{}, false
}

func tempComposeFile() (string, func(), error) {
	f, err := os.CreateTemp("", "nkfile-compose-*.yaml")
	if err != nil {
		return "", nil, err
	}
	path := f.Name()
	_ = f.Close()
	return path, func() { _ = os.Remove(path) }, nil
}
