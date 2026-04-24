package kata

import (
	"fmt"
	"os"

	"github.com/containerd/errdefs"
	"naokiagents/service/core/ports/output"
)

func wrapDialErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
}

// wrapPullErr maps image pull / resolve failures to port sentinels.
func wrapPullErr(err error) error {
	if err == nil {
		return nil
	}
	if errdefs.IsNotFound(err) {
		return fmt.Errorf("%w: %v", output.ErrImageNotFound, err)
	}
	if errdefs.IsUnavailable(err) {
		return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	if errdefs.IsFailedPrecondition(err) || errdefs.IsInvalidArgument(err) {
		return fmt.Errorf("%w: %v", output.ErrImageNotFound, err)
	}
	return err
}

// wrapContainerdErr maps general containerd API errors to port sentinels.
func wrapContainerdErr(err error) error {
	if err == nil {
		return nil
	}
	if errdefs.IsNotFound(err) {
		return fmt.Errorf("%w: %v", output.ErrContainerNotFound, err)
	}
	if errdefs.IsUnavailable(err) {
		return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	if errdefs.IsResourceExhausted(err) {
		return fmt.Errorf("%w: %v", output.ErrResourceExhausted, err)
	}
	return err
}

func translateFSErr(err error) error {
	if err == nil {
		return nil
	}
	if os.IsNotExist(err) {
		return fmt.Errorf("%w: %v", output.ErrContainerNotFound, err)
	}
	return err
}
