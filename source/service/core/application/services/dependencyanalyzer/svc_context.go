package dependencyanalyzer

import (
	"context"
	"fmt"
	"sort"
	"strings"

	execrepo "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type analyzeContext struct {
	self      *ticket.Ticket
	orgID     string
	projectID string
	peers     []ticket.Ticket
	peerFiles map[string][]string // peer ticket id -> paths
}

func (s *service) loadAnalyzeContext(ctx context.Context, ticketID string) (*analyzeContext, error) {
	if err := validateTicketID(ticketID); err != nil {
		return nil, err
	}
	if s.deps.Tickets == nil || s.deps.Trackers == nil {
		return &analyzeContext{}, nil
	}

	tk, err := s.deps.Tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, fmt.Errorf("dependencyanalyzer: ticket not found: %s", ticketID)
	}

	tracker, err := s.deps.Trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, fmt.Errorf("dependencyanalyzer: tracker not found: %s", tk.TicketTrackerID)
	}

	peers, err := s.deps.Tickets.ListByProjectAndStatuses(ctx, tracker.ProjectID, []ticket.Status{
		ticket.StatusToDo,
		ticket.StatusInProgress,
		ticket.StatusInReview,
	})
	if err != nil {
		return nil, fmt.Errorf("list peers: %w", err)
	}
	filtered := make([]ticket.Ticket, 0, len(peers))
	for _, p := range peers {
		if p.ID != ticketID {
			filtered = append(filtered, p)
		}
	}

	ac := &analyzeContext{
		self:      tk,
		orgID:     tracker.OrganizationID,
		projectID: tracker.ProjectID,
		peers:     filtered,
		peerFiles: map[string][]string{},
	}
	if err := s.loadPeerPRFiles(ctx, ac); err != nil {
		return nil, err
	}
	return ac, nil
}

// loadPeerPRFiles loads changed file paths for active peers from linked VCS repos.
//
// Deprecated: requires open PRs on naokiExecBranchPrefix; in-progress peers without
// a published PR have empty peerFiles. IP-438.
func (s *service) loadPeerPRFiles(ctx context.Context, ac *analyzeContext) error {
	if s.deps.Links == nil || s.deps.VCS == nil || s.deps.Installations == nil {
		return nil
	}
	links, err := s.deps.Links.ListByProjectWithRepo(ctx, ac.projectID)
	if err != nil {
		return fmt.Errorf("list repo links: %w", err)
	}
	peerSet := make(map[string]struct{}, len(ac.peers))
	for _, p := range ac.peers {
		peerSet[p.ID] = struct{}{}
	}

	for _, row := range links {
		owner, name, err := execrepo.SplitFullName(row.Repository.FullName)
		if err != nil {
			s.logWarn(ctx, "dependencyanalyzer: invalid repo full name",
				"ticket_id", ac.self.ID, "repo", row.Repository.FullName, "err", err)
			continue
		}
		repoKey := owner + "/" + name
		inst, err := s.deps.Installations.GetByID(ctx, row.Repository.InstallationID)
		if err != nil {
			s.logWarn(ctx, "dependencyanalyzer: vcs peer files lookup failed",
				"ticket_id", ac.self.ID, "repo", repoKey, "stage", "installation", "err", err)
			continue
		}
		if inst == nil {
			s.logWarn(ctx, "dependencyanalyzer: vcs peer files lookup failed",
				"ticket_id", ac.self.ID, "repo", repoKey, "stage", "installation", "err", "not found")
			continue
		}
		provider, err := s.deps.VCS.ForInstallation(ctx, inst.InstallationRID)
		if err != nil {
			s.logWarn(ctx, "dependencyanalyzer: vcs peer files lookup failed",
				"ticket_id", ac.self.ID, "repo", repoKey, "stage", "provider", "err", err)
			continue
		}
		prs, err := provider.ListOpenPullRequests(ctx, owner, name, output.ListOpenPROpts{
			HeadBranchPrefix: naokiExecBranchPrefix,
		})
		if err != nil {
			s.logWarn(ctx, "dependencyanalyzer: vcs peer files lookup failed",
				"ticket_id", ac.self.ID, "repo", repoKey, "stage", "list_open_prs", "err", err)
			continue
		}
		for _, pr := range prs {
			peerID := ticketIDFromExecBranch(pr.HeadBranch)
			if peerID == "" {
				continue
			}
			if _, ok := peerSet[peerID]; !ok {
				continue
			}
			files, err := s.listPRFilesCached(ctx, provider, owner, name, pr.Number)
			if err != nil {
				s.logWarn(ctx, "dependencyanalyzer: vcs peer files lookup failed",
					"ticket_id", ac.self.ID, "repo", repoKey, "stage", "list_pr_files",
					"peer_ticket_id", peerID, "pr_number", pr.Number, "err", err)
				continue
			}
			paths := make([]string, 0, len(files))
			for _, f := range files {
				paths = append(paths, f.Filename)
			}
			ac.peerFiles[peerID] = append(ac.peerFiles[peerID], paths...)
		}
	}
	for _, peer := range ac.peers {
		if len(ac.peerFiles[peer.ID]) == 0 {
			s.logInfo(ctx, "dependencyanalyzer: in_progress_no_pr_skipped",
				"ticket_id", ac.self.ID, "peer_ticket_id", peer.ID)
		}
	}
	return nil
}

func (s *service) listPRFilesCached(ctx context.Context, provider output.VCSProvider, owner, repo string, prNumber int) ([]vcs.PRFile, error) {
	key := prFileCacheKey(owner, repo, prNumber)
	if files, ok := s.cache.Get(key); ok {
		return files, nil
	}
	files, err := provider.ListPRFiles(ctx, owner, repo, prNumber)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, files)
	return files, nil
}

func ticketIDFromExecBranch(branch string) string {
	if !strings.HasPrefix(branch, naokiExecBranchPrefix) {
		return ""
	}
	rest := strings.TrimPrefix(branch, naokiExecBranchPrefix)
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	return parts[0]
}

func (s *service) latestEvaluatedPayload(ctx context.Context, ticketID string) []byte {
	if s.deps.Events == nil {
		return nil
	}
	ev, err := s.deps.Events.LastByKind(ctx, ticketID, ticketevent.KindEvaluated)
	if err != nil || ev == nil {
		return nil
	}
	return ev.Payload
}

func sortBlockers(blockers []DetectedBlocker) {
	sort.Slice(blockers, func(i, j int) bool {
		if blockers[i].Confidence == blockers[j].Confidence {
			return blockers[i].BlockerTicketID < blockers[j].BlockerTicketID
		}
		return blockers[i].Confidence > blockers[j].Confidence
	})
}
