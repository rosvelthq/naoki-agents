package docker

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/docker/docker/api/types/image"
	"naokiagents/services/ecosystem/internal/pod"
)

// pullImage ensures ref is available on the daemon. When the image is already
// present locally (common for local tags like naoki/yasui-*:…), skip the pull.
// Otherwise request a pull and drain the progress stream.
// "no such image" / pull 404 maps to [pod.ErrImageNotFound]; other
// failures bubble up unchanged.
func (r *Runtime) pullImage(ctx context.Context, ref string) error {
	ref = ResolvePullRef(r.cfg.OCIPullRegistryHost, r.cfg.OCIPullRepository, ref)
	if _, _, err := r.cli.ImageInspectWithRaw(ctx, ref); err == nil {
		return nil
	}
	opts := image.PullOptions{}
	if r.cfg.TargetPlatform != "" {
		opts.Platform = r.cfg.TargetPlatform
	}
	rc, err := r.cli.ImagePull(ctx, ref, opts)
	if err != nil {
		if isImageNotFoundErr(err) {
			return errors.Join(pod.ErrImageNotFound, err)
		}
		return translateError(err)
	}
	defer rc.Close()
	if _, err := io.Copy(io.Discard, rc); err != nil {
		return err
	}
	return nil
}

func isImageNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "manifest unknown") ||
		strings.Contains(msg, "not found") ||
		strings.Contains(msg, "no such image")
}
