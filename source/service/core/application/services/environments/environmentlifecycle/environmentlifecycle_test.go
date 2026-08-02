package environmentlifecycle

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type fakeEnvironmentRepository struct {
	output.EnvironmentRepository

	rows             map[string]*domainenvironment.Environment
	active           *domainenvironment.Environment
	inserted         []domainenvironment.Environment
	updated          []domainenvironment.Environment
	deletedEndpoints []string
	insertErr        error
	updateErr        error
}

func newFakeEnvironmentRepository() *fakeEnvironmentRepository {
	return &fakeEnvironmentRepository{rows: map[string]*domainenvironment.Environment{}}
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

func (f *fakeEnvironmentRepository) DeleteEndpointsByEnvironmentID(_ context.Context, environmentID string) error {
	f.deletedEndpoints = append(f.deletedEndpoints, environmentID)
	return nil
}

type fakeEnvironmentsProvider struct {
	output.EnvironmentsProvider

	listed      []output.ListedEnvironment
	removed     []string
	removeErr   error
	execs       []string
	listCalls   int
	reListEmpty bool
}

func (f *fakeEnvironmentsProvider) List(context.Context, map[string]string) ([]output.ListedEnvironment, error) {
	f.listCalls++
	if f.reListEmpty && f.listCalls > 1 {
		return nil, nil
	}
	return f.listed, nil
}

func (f *fakeEnvironmentsProvider) Remove(_ context.Context, id string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, id)
	return nil
}

func (f *fakeEnvironmentsProvider) ExecContainer(_ context.Context, containerID string, command []string, _ string) (output.ExecResult, error) {
	f.execs = append(f.execs, containerID+":"+strings.Join(command, " "))
	// Not a git repo → Persist no-ops so teardown tests stay focused on remove order.
	if len(command) >= 4 && command[0] == "git" && command[3] == "--is-inside-work-tree" {
		return output.ExecResult{ExitCode: 128, Stderr: "not a git repository"}, nil
	}
	return output.ExecResult{ExitCode: 0}, nil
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
