package dependencyanalyzer

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func (s *service) detectShippedPathBlocker(ctx context.Context, ticketID string, shippedPaths []string) (*DetectedBlocker, error) {
	if err := validateTicketID(ticketID); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ac, err := s.loadAnalyzeContext(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if ac.self == nil {
		return nil, nil
	}

	var top *DetectedBlocker
	for _, peer := range ac.peers {
		overlap := library.DetectFileOverlap(shippedPaths, ac.peerFiles[peer.ID])
		if overlap.SkippedNoInputs || ClassifyConfidence(overlap.Confidence) != ActionAutoBlock {
			continue
		}
		blocker := DetectedBlocker{
			DependentTicketID: ticketID,
			BlockerTicketID:   peer.ID,
			Confidence:        overlap.Confidence,
			Kind:              BlockerKindFileOverlap,
			Reason:            fmt.Sprintf("file overlap %.0f%%", overlap.OverlapRatio*100),
			Details:           strings.Join(overlap.OverlapPaths, ", "),
		}
		if top == nil || blocker.Confidence > top.Confidence {
			copy := blocker
			top = &copy
		}
	}
	return top, nil
}
