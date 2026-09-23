package podbridge

import (
	"errors"

	"naokiagents/service/core/ports/output/pod"
	"naokiagents/services/ecosystem"
)

// mapErr classifies a driver error using the sentinels that are the only
// portable signal the legacy port defines. An unclassified driver error is
// internal because the caller has no reliable condition on which to branch.
func mapErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if ecosystem.CodeOf(err) != "" {
		return err
	}

	var code ecosystem.Code
	switch {
	case errors.Is(err, pod.ErrImageNotFound):
		code = ecosystem.CodeNotFound
	case errors.Is(err, pod.ErrPodNotFound):
		code = ecosystem.CodeNotFound
	case errors.Is(err, pod.ErrEcosystemDisconnected):
		code = ecosystem.CodeNotFound
	case errors.Is(err, pod.ErrResourceExhausted):
		code = ecosystem.CodeExhausted
	case errors.Is(err, pod.ErrDriverUnavailable):
		code = ecosystem.CodeUnavailable
	case errors.Is(err, pod.ErrEcosystemIDRequiredForBridge):
		code = ecosystem.CodeInvalid
	case errors.Is(err, pod.ErrToolUnsupported):
		code = ecosystem.CodeUnsupported
	case errors.Is(err, pod.ErrInfrastructure):
		code = ecosystem.CodeInternal
	default:
		code = ecosystem.CodeInternal
	}
	return ecosystem.Wrap(code, op, err)
}
