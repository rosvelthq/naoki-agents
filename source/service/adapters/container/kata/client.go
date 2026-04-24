package kata

import (
	"context"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
)

func dial(ctx context.Context, cfg Config) (*containerd.Client, context.Context, error) {
	cli, err := containerd.New(cfg.Address, containerd.WithDefaultNamespace(cfg.Namespace))
	if err != nil {
		return nil, nil, wrapDialErr(err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := cli.Version(pingCtx); err != nil {
		_ = cli.Close()
		return nil, nil, wrapDialErr(err)
	}
	return cli, namespaces.WithNamespace(ctx, cfg.Namespace), nil
}
