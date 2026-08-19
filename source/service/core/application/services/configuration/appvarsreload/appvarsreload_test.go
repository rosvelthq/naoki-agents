package appvarsreload_test

import (
	"context"
	"testing"

	service "naokiagents/service/core/application/services/configuration/appvarsreload"
	"naokiagents/service/core/domain/appvars"
)

type blockingSource struct {
	entered chan struct{}
	release chan struct{}
}

func (s *blockingSource) LoadAppvars(context.Context) (appvars.SnapshotData, error) {
	s.entered <- struct{}{}
	<-s.release
	return appvars.SnapshotData{}, nil
}

func TestReloadSerializesConcurrentRevisions(t *testing.T) {
	source := &blockingSource{entered: make(chan struct{}, 2), release: make(chan struct{}, 2)}
	svc := service.NewService(source, appvars.NewRegistry())
	done := make(chan error, 2)
	go func() { done <- svc.Reload(context.Background()) }()
	<-source.entered
	go func() { done <- svc.Reload(context.Background()) }()
	select {
	case <-source.entered:
		t.Fatal("second source transaction entered before first reload published")
	default:
	}
	source.release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-source.entered
	source.release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
