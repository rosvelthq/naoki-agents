package boot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/application/usecases/testutil"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/services/ecosystem"
)

func TestExecute_MissingStoredImageDoesNotSurfaceManifestUnknown(t *testing.T) {
	staleDigest := "sha256:" + strings.Repeat("a", 64)
	var last domainenvironment.Environment
	envRepo := &testutil.MockEnvironmentRepository{
		UpdateFn: func(_ context.Context, row domainenvironment.Environment) error { last = row; return nil },
		GetByIDFn: func(_ context.Context, id string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{
				ID: id, TicketID: "tkt-1", ProjectID: "proj-1", OrganizationID: "org-1",
				Status: domainenvironment.StatusBooting,
			}, nil
		},
	}
	// Model the registry's pull response for a manifest deleted after evaluation.
	registryManifests := map[string]bool{}
	provisions := 0
	builds := &testutil.MockRepoImageBuildRepository{
		GetLatestFn: func(context.Context, string) (*repoimagebuild.Build, error) {
			return &repoimagebuild.Build{
				ID: "build-1", RepositoryID: "repo-1",
				Fingerprint: "sha256:" + strings.Repeat("b", 64),
				Status:      repoimagebuild.StatusSucceeded,
				Digest:      staleDigest,
			}, nil
		},
	}
	uc := newPhaseBootUseCase(envRepo, &testutil.MockEcosystem{
		ProvisionFunc: func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
			provisions++
			for _, unit := range spec.Units {
				if !registryManifests[unit.Image] {
					return ecosystem.Provisioned{}, fmt.Errorf(
						"Provision: EXHAUSTED: GET https://registry.example/v2/environments/manifests/%s: MANIFEST_UNKNOWN: Requested image not found",
						unit.Image,
					)
				}
			}
			return ecosystem.Provisioned{}, nil
		},
	}, builds)

	builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) {
		return "", false, nil
	}}
	var queued []job.Job
	queue := &testutil.MockJobQueue{
		ListByKeysFn: func(context.Context, []string, bool) ([]job.Job, error) { return queued, nil },
		EnqueueFn:    func(_ context.Context, j job.Job) (job.Job, error) { queued = append(queued, j); return j, nil },
	}
	uc.images = environmentimages.NewService(builder, builds, queue, jobdispatch.New(queue, nil))
	want := "The image for repo expired and is being rebuilt; start the preview again in a minute."
	for range 2 {
		_, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
		if err == nil || err.Error() != want {
			t.Fatalf("missing image error = %v, want %q", err, want)
		}
		if last.Status != domainenvironment.StatusError || last.LastError != want {
			t.Fatalf("environment = %+v", last)
		}
	}
	if provisions != 0 || len(queued) != 1 || queued[0].Kind != job.KindNaokifileEvaluation || queued[0].OrganizationID != "org-1" {
		t.Fatalf("provisions=%d queued=%+v", provisions, queued)
	}
}

func TestExecute_UsesResolvedTagDigestBeforeProvisioning(t *testing.T) {
	fresh := "sha256:" + strings.Repeat("c", 64)
	ref := "registry.example/environments@" + fresh
	var stored string
	builds := phaseImageBuilds()
	uc := newPhaseBootUseCase(&testutil.MockEnvironmentRepository{
		GetByIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", Status: domainenvironment.StatusBooting}, nil
		},
	}, &testutil.MockEcosystem{
		Decl:     ecosystem.Declaration{Driver: "test", Capabilities: []ecosystem.Capability{ecosystem.CapBootCommand, ecosystem.CapPublishedPorts}},
		ExecFunc: bootExecSuccess,
		ProvisionFunc: func(_ context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error) {
			if len(spec.Units) != 1 || spec.Units[0].Image != ref || stored != fresh {
				t.Fatalf("units=%+v stored=%q", spec.Units, stored)
			}
			return ecosystem.Provisioned{Ref: "eco-1", Units: []ecosystem.ProvisionedUnit{{
				Name: spec.Units[0].Name, Ref: "unit-1",
				Address: ecosystem.Address{Ports: []ecosystem.PortBinding{{UnitPort: 8080, PublishedPort: 18080}}},
			}}}, nil
		},
	}, builds)
	builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) {
		return ref, true, nil
	}}
	builds.MarkSucceededFn = func(_ context.Context, _, digest string) error {
		stored = digest
		return nil
	}
	queue := &testutil.MockJobQueue{}
	uc.images = environmentimages.NewService(builder, builds, queue, jobdispatch.New(queue, nil))
	resp, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if err != nil || resp.Status != string(domainenvironment.StatusRunning) {
		t.Fatalf("response=%+v error=%v", resp, err)
	}
}

func TestExecute_RegistryFailureDoesNotEnqueueOrProvision(t *testing.T) {
	failure := errors.New("registry unauthorized")
	builds := phaseImageBuilds()
	uc := newPhaseBootUseCase(&testutil.MockEnvironmentRepository{
		GetByIDFn: func(context.Context, string) (*domainenvironment.Environment, error) {
			return &domainenvironment.Environment{ID: "env-1", TicketID: "tkt-1", OrganizationID: "org-1", Status: domainenvironment.StatusBooting}, nil
		},
	}, &testutil.MockEcosystem{
		ProvisionFunc: func(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
			t.Fatal("provisioned after resolve failed")
			return ecosystem.Provisioned{}, nil
		},
	}, builds)
	builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) { return "", false, failure }}
	queue := &testutil.MockJobQueue{EnqueueFn: func(context.Context, job.Job) (job.Job, error) {
		t.Fatal("enqueued on registry error")
		return job.Job{}, nil
	}}
	uc.images = environmentimages.NewService(builder, builds, queue, jobdispatch.New(queue, nil))
	_, err := uc.Execute(context.Background(), Command{EnvironmentID: "env-1"})
	if !errors.Is(err, failure) {
		t.Fatalf("Execute = %v, want registry error", err)
	}
}
