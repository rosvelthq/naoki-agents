package boot

import (
	"context"
	"fmt"
	"strings"

	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/phases"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/variable"
	"naokiagents/services/ecosystem"
)

// RetryApp re-runs the application phases inside the existing units. It never
// provisions or destroys infrastructure.
func (u *UseCase) RetryApp(ctx context.Context, environmentID string) error {
	row, err := u.environments.GetByID(ctx, environmentID)
	if err != nil {
		return fmt.Errorf("get environment: %w", err)
	}
	if row == nil {
		return fmt.Errorf("environment not found: %s", environmentID)
	}
	if row.Status != domainenvironment.StatusRunning {
		return fmt.Errorf("environment %s is %s, expected RUNNING", row.ID, row.Status)
	}
	workspaces, runMode, target, err := u.resolveWorkspaces(ctx, row.TicketID)
	if err != nil {
		return err
	}
	resolved, err := phases.Resolve(workspaces, phases.ResolveOptions{
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
		Target:            string(target),
	})
	if err != nil {
		return err
	}
	endpoints, err := u.environments.ListEndpointsByEnvironmentID(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("list endpoints: %w", err)
	}
	refs := make(map[string]ecosystem.UnitRef, len(endpoints))
	for _, endpoint := range endpoints {
		if endpoint.ContainerName != "" && endpoint.ContainerRef != "" {
			refs[endpoint.ContainerName] = ecosystem.UnitRef(endpoint.ContainerRef)
		}
	}

	decl := u.ecosystems.Declaration()
	plans := make([]servicePlan, 0, len(workspaces))
	for _, ws := range workspaces {
		key := envshared.ServiceName(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		_, plan, err := u.unitSpecFor(row.ID, row.TicketID, ws, key, resolved.Bindings[key], resolved.Peers, resolved.NKI, execlib.BranchName(row.TicketID), decl)
		if err != nil {
			return redactRetryError(workspaces, fmt.Errorf("%s: %w", key, err))
		}
		plans = append(plans, plan)
	}

	var entryRef ecosystem.UnitRef
	for _, plan := range plans {
		ref := refs[plan.key]
		if ref == "" {
			slugs, _ := envshared.DeclaredNkiServiceSlugs(envshared.Service{ShortName: plan.ws.ShortName, Naoki: plan.ws.Naoki})
			for _, slug := range slugs {
				if refs[slug] != "" {
					ref = refs[slug]
					break
				}
			}
		}
		if ref == "" {
			return redactRetryError(workspaces, fmt.Errorf("%s: stored unit reference not found", plan.key))
		}
		if plan.key == resolved.Entry.Key {
			entryRef = ref
		}
		if err := u.retryService(ctx, row, plan, ref, runMode); err != nil {
			return redactRetryError(workspaces, fmt.Errorf("%s: %w", plan.key, err))
		}
	}
	if entryRef == "" {
		return redactRetryError(workspaces, fmt.Errorf("entry service %q has no stored unit", resolved.Entry.Key))
	}
	envshared.ReportAppPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseWaiting)
	if err := envshared.WaitEnvironmentReady(ctx, u.executorFor(entryRef), resolved.Entry.Port, resolved.Entry.HealthPath, u.cfg.ReadinessTimeout); err != nil {
		return redactRetryError(workspaces, err)
	}
	return nil
}

func (u *UseCase) retryService(ctx context.Context, row *domainenvironment.Environment, plan servicePlan, ref ecosystem.UnitRef, runMode variable.RunMode) error {
	booted := phases.Booted{Key: plan.key, Pod: u.executorFor(ref), WorkingDir: plan.workingDir}
	values := phases.ScriptValues{
		EnvValues:    envshared.EnvValuesWithMeta(plan.ws.Env.EnvValues, plan.meta),
		SecretValues: plan.ws.Env.SecretValues,
	}
	envshared.ReportAppPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseInstalling)
	if err := u.runBootScript(ctx, booted, plan.ws, naokifile.SetupScriptName, values); err != nil {
		return err
	}
	if runMode == variable.RunModeBuildStart {
		envshared.ReportAppPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseBuilding)
		if err := u.runBootScript(ctx, booted, plan.ws, naokifile.BuildScriptName, values); err != nil {
			return err
		}
	}
	run, err := runScriptFor(plan.ws, runMode)
	if err != nil {
		return err
	}
	envshared.ReportAppPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseStarting)
	return phases.RestartSupervisor(ctx, booted, run)
}

func redactRetryError(workspaces []proclib.Workspace, err error) error {
	return fmt.Errorf("%s", strings.TrimSpace(redactApplicationError(workspaces, err.Error())))
}
