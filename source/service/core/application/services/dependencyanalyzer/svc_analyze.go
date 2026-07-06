package dependencyanalyzer

import (
	"context"
	"fmt"
	"strings"

	evalappend "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func (s *service) AnalyzeDependencies(ctx context.Context, ticketID string) (AnalyzeResult, error) {
	if err := ctx.Err(); err != nil {
		return AnalyzeResult{}, err
	}
	ac, err := s.loadAnalyzeContext(ctx, ticketID)
	if err != nil {
		return AnalyzeResult{}, err
	}
	if ac.self == nil {
		return AnalyzeResult{TicketID: strings.TrimSpace(ticketID)}, nil
	}

	evalPayload := s.latestEvaluatedPayload(ctx, ticketID)
	var extras []string
	if name := strings.TrimSpace(ac.self.Name); name != "" {
		extras = append(extras, name)
	}
	if msg := evalappend.DisplayMessage(evalPayload); msg != "" {
		extras = append(extras, msg)
	}
	candidates := library.CandidatePaths(ac.self.Description, evalPayload, extras...)
	textCorpus := ac.self.Description
	if name := strings.TrimSpace(ac.self.Name); name != "" {
		textCorpus = name + "\n" + textCorpus
	}
	if msg := evalappend.DisplayMessage(evalPayload); msg != "" {
		textCorpus += "\n" + msg
	}
	if msg := evalappend.TechnicalMessage(evalPayload); msg != "" {
		textCorpus += "\n" + msg
	}

	blockers := s.detectBlockers(ticketID, textCorpus, candidates, ac)
	sortBlockers(blockers)
	s.logLogOnlyBlockers(ctx, ticketID, blockers)

	return AnalyzeResult{
		TicketID: ticketID,
		Blockers: blockers,
	}, nil
}

func (s *service) detectBlockers(selfID, textCorpus string, candidates []string, ac *analyzeContext) []DetectedBlocker {
	var blockers []DetectedBlocker

	for _, m := range library.DetectTextualReferences(textCorpus, selfID, ac.peers) {
		blockers = appendBlocker(blockers, DetectedBlocker{
			DependentTicketID: selfID,
			BlockerTicketID:   m.PeerTicketID,
			Confidence:        m.Confidence,
			Kind:              BlockerKindTextualReference,
			Reason:            m.Reason,
		})
	}

	for _, peer := range ac.peers {
		peerPaths := ac.peerFiles[peer.ID]
		peerCandidates := candidates
		if len(peerCandidates) == 0 {
			peerCandidates = library.SupplementCandidatesFromCorpus(textCorpus, peerPaths)
		}
		if overlap := library.DetectFileOverlap(peerCandidates, peerPaths); !overlap.SkippedNoInputs && overlap.Confidence > 0 {
			blockers = appendBlocker(blockers, DetectedBlocker{
				DependentTicketID: selfID,
				BlockerTicketID:   peer.ID,
				Confidence:        overlap.Confidence,
				Kind:              BlockerKindFileOverlap,
				Reason:            fmt.Sprintf("file overlap %.0f%%", overlap.OverlapRatio*100),
				Details:           strings.Join(overlap.OverlapPaths, ", "),
			})
		}
		if mig, ok := library.DetectMigrationConflict(textCorpus, peerPaths); ok {
			blockers = appendBlocker(blockers, DetectedBlocker{
				DependentTicketID: selfID,
				BlockerTicketID:   peer.ID,
				Confidence:        mig.Confidence,
				Kind:              BlockerKindMigration,
				Reason:            mig.Reason,
			})
		}
	}
	return blockers
}

func appendBlocker(blockers []DetectedBlocker, b DetectedBlocker) []DetectedBlocker {
	for i, existing := range blockers {
		if existing.BlockerTicketID == b.BlockerTicketID {
			if b.Confidence > existing.Confidence {
				blockers[i] = b
			}
			return blockers
		}
	}
	return append(blockers, b)
}

func topAutoBlocker(blockers []DetectedBlocker) *DetectedBlocker {
	var top *DetectedBlocker
	for i := range blockers {
		b := blockers[i]
		if ClassifyConfidence(b.Confidence) != ActionAutoBlock {
			continue
		}
		if top == nil || b.Confidence > top.Confidence {
			copy := b
			top = &copy
		}
	}
	return top
}

func suggestBlockers(blockers []DetectedBlocker) []DetectedBlocker {
	var out []DetectedBlocker
	for _, b := range blockers {
		if ClassifyConfidence(b.Confidence) == ActionSuggest {
			out = append(out, b)
		}
	}
	return out
}
