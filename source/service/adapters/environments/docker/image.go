package docker

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/docker/docker/api/types/image"
	"naokiagents/service/core/ports/output"
)

func resolvePullRef(host, repo, image string) string {
	if image == "" || host == "" || repo == "" {
		return image
	}
	if strings.Contains(image, "/") || strings.Contains(image, "@") {
		return image
	}
	return host + "/" + repo + "@" + image
}

// pullImage requests the daemon to pull ref and drains the progress stream.
// "no such image" / pull 404 maps to [output.ErrImageNotFound]; other
// failures bubble up unchanged.
func (r *Runtime) pullImage(ctx context.Context, ref string) error {
	opts := image.PullOptions{}
	if r.cfg.TargetPlatform != "" {
		opts.Platform = r.cfg.TargetPlatform
	}
	rc, err := r.cli.ImagePull(ctx, ref, opts)
	if err != nil {
		if isImageNotFoundErr(err) {
			return errors.Join(output.ErrImageNotFound, err)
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
