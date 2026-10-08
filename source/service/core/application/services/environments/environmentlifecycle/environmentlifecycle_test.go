package environmentlifecycle

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

type fakeEnvironmentRepository struct {
	output.EnvironmentRepository

	rows             map[string]*domainenvironment.Environment
	endpoints        map[string][]domainenvironment.Endpoint
	endpointsErr     error
	active           *domainenvironment.Environment
	inserted         []domainenvironment.Environment
	updated          []domainenvironment.Environment
	phases           []domainenvironment.Phase
	deletedEndpoints []string
	insertErr        error
	updateErr        error
}

func newFakeEnvironmentRepository() *fakeEnvironmentRepository {
	return &fakeEnvironmentRepository{
		rows:      map[string]*domainenvironment.Environment{},
		endpoints: map[string][]domainenvironment.Endpoint{},
	}
}

func (f *fakeEnvironmentRepository) Insert(_ context.Context, p domainenvironment.Environment) (*domainenvironment.Environment, error) {
	if f.insertErr != nil {
		return nil, f.insertErr
	}
	p.ID = fmt.Sprintf("env-%d", len(f.inserted)+1)
	f.inserted = append(f.inserted, p)
	row := p
	f.rows[p.ID] = &row
	return &row, nil
}

func (f *fakeEnvironmentRepository) GetByID(_ context.Context, id string) (*domainenvironment.Environment, error) {
	row, ok := f.rows[id]
	if !ok {
		return nil, nil
	}
	cp := *row
	return &cp, nil
}

func (f *fakeEnvironmentRepository) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	return f.active, nil
}

func (f *fakeEnvironmentRepository) Update(_ context.Context, p domainenvironment.Environment) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updated = append(f.updated, p)
	row := p
	f.rows[p.ID] = &row
	return nil
}

func (f *fakeEnvironmentRepository) SetPhase(_ context.Context, id string, phase domainenvironment.Phase) error {
	f.phases = append(f.phases, phase)
	if row, ok := f.rows[id]; ok {
		row.Phase = phase
	}
	return nil
}

func (f *fakeEnvironmentRepository) ListEndpointsByEnvironmentID(_ context.Context, environmentID string) ([]domainenvironment.Endpoint, error) {
	if f.endpointsErr != nil {
		return nil, f.endpointsErr
	}
	return f.endpoints[environmentID], nil
}

func (f *fakeEnvironmentRepository) DeleteEndpointsByEnvironmentID(_ context.Context, environmentID string) error {
	f.deletedEndpoints = append(f.deletedEndpoints, environmentID)
	return nil
}

// fakeEcosystems is the Ecosystems service as this package sees it: exec inside a
// unit and destroy a whole ecosystem. It does not embed a wider interface, so a call
// to a verb the port does not name will not compile instead of panicking at run time.
type fakeEcosystems struct {
	destroyed  []string
	destroyErr error
	execs      []string
	execErr    error
	// order is every call in the order it arrived, so a test can pin that persisting
	// happens while the units are still alive.
	order []string
}

func (f *fakeEcosystems) Destroy(_ context.Context, ref ecosystem.EcosystemRef) error {
	f.order = append(f.order, "destroy")
	if f.destroyErr != nil {
		return f.destroyErr
	}
	f.destroyed = append(f.destroyed, string(ref))
	return nil
}

func (f *fakeEcosystems) Exec(_ context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	f.execs = append(f.execs, string(ref)+":"+strings.Join(cmd.Argv, " "))
	f.order = append(f.order, "exec")
	if f.execErr != nil {
		return ecosystem.ExecResult{}, f.execErr
	}
	// Not a git repo → Persist no-ops so teardown tests stay focused on removal.
	if len(cmd.Argv) >= 4 && cmd.Argv[0] == "git" && cmd.Argv[3] == "--is-inside-work-tree" {
		return ecosystem.ExecResult{ExitCode: 128, Stderr: "not a git repository"}, nil
	}
	return ecosystem.ExecResult{ExitCode: 0}, nil
}

type fakeJobDispatch struct {
	requests   []interfaces.JobEnqueueRequest
	enqueueErr error
}

func (f *fakeJobDispatch) Enqueue(_ context.Context, requests ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	if f.enqueueErr != nil {
		return nil, f.enqueueErr
	}
	f.requests = append(f.requests, requests...)
	return make([]job.Job, len(requests)), nil
}

type fakeBroadcast struct {
	envelopes []interfaces.BroadcastEnvelope
}

func (f *fakeBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	f.envelopes = append(f.envelopes, envelopes...)
	return nil
}
