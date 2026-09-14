package sessionagent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	domainenvironment "naokiagents/service/core/domain/environment"
)

// How long we wait for npm run dev (etc.) to answer after a soft restart.
const entryEnsureTimeout = 90 * time.Second

const entryEnsurePoll = 2 * time.Second

// ensureEntryReady verifies the entry service still serves HTTP. When the
// control-plane row is RUNNING but the child (npm run dev) is mid-restart or
// crashed, the proxy returns "upstream unavailable" and the preview looks blank.
// Soft-restart via naoki-run.restart (no git pull — session writes are local).
func (s *service) ensureEntryReady(ctx context.Context, environmentID string) error {
	if s == nil || s.provider == nil || s.envs == nil || strings.TrimSpace(environmentID) == "" {
		return nil
	}
	eps, err := s.envs.ListEndpointsByEnvironmentID(ctx, environmentID)
	if err != nil {
		return fmt.Errorf("list endpoints: %w", err)
	}
	entry, ok := envshared.PickEntryEndpoint(eps)
	if !ok || strings.TrimSpace(entry.ContainerRef) == "" {
		return nil
	}
	port := entry.ContainerPort
	if port <= 0 {
		port = domainenvironment.DefaultPort
	}
	if s.probeEntryHTTP(ctx, entry.ContainerRef, port) {
		return nil
	}
	if err := s.softRestartRun(ctx, eps); err != nil {
		return fmt.Errorf("soft restart entry: %w", err)
	}
	deadline := time.Now().Add(entryEnsureTimeout)
	for {
		if s.probeEntryHTTP(ctx, entry.ContainerRef, port) {
			return nil
		}
		if !deadline.After(time.Now()) {
			return fmt.Errorf("entry HTTP not ready on port %d after soft restart", port)
		}
		timer := time.NewTimer(entryEnsurePoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *service) probeEntryHTTP(ctx context.Context, containerRef string, port int) bool {
	probe := envshared.HTTPProbeShell(port, "/")
	res, err := s.provider.Exec(ctx, containerRef, []string{"/bin/sh", "-c", probe}, "/")
	return err == nil && res.ExitCode == 0
}

func (s *service) softRestartRun(ctx context.Context, eps []domainenvironment.Endpoint) error {
	seen := make(map[string]struct{}, len(eps))
	var lastErr error
	touched := 0
	for _, ep := range eps {
		ref := strings.TrimSpace(ep.ContainerRef)
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		res, err := s.provider.Exec(ctx, ref, []string{"/bin/sh", "-c", "touch /tmp/naoki-run.restart"}, "/")
		if err != nil {
			lastErr = err
			continue
		}
		if res.ExitCode != 0 {
			lastErr = fmt.Errorf("touch restart exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
			continue
		}
		touched++
	}
	if touched == 0 {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("no container refs to soft-restart")
	}
	return nil
}

// ensurePreviewAfterTurn re-checks entry HTTP after a session turn so the
// workbench can refresh the preview once npm run dev is answering again.
func (s *service) ensurePreviewAfterTurn(ctx context.Context, req interfaces.SessionAgentTurnRequest) string {
	if s.envs == nil || req.Ticket == nil {
		return ""
	}
	active, err := s.envs.GetActiveByTicketID(ctx, req.Ticket.ID)
	if err != nil || active == nil || active.Status != domainenvironment.StatusRunning {
		return ""
	}
	if err := s.ensureEntryReady(ctx, active.ID); err != nil {
		if req.Events.OnEnvironmentFailed != nil {
			req.Events.OnEnvironmentFailed(ctx, "entry_not_ready", err.Error())
		}
		return "preview entry not ready: " + err.Error()
	}
	if req.Events.OnEnvironmentReady != nil {
		req.Events.OnEnvironmentReady(ctx, active.ID, s.endpointMaps(ctx, active.ID))
	}
	return ""
}
