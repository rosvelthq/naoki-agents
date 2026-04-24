package kata

import (
	"context"

	containerd "github.com/containerd/containerd/v2/client"
)

func (r *Runtime) pullImage(ctx context.Context, ref string) (containerd.Image, error) {
	img, err := r.cli.Pull(ctx, ref,
		containerd.WithPullUnpack,
		containerd.WithPullSnapshotter(r.cfg.Snapshotter),
		containerd.WithPlatform(r.cfg.TargetPlatform),
	)
	if err != nil {
		return nil, wrapPullErr(err)
	}
	return img, nil
}
