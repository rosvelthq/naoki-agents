package bootstrap

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/services/ecosystem"
)

// Provisioner is what this use case needs of the Ecosystems service: bring one
// workspace unit up, run commands in it, tear it down, and say what it honours.
//
// It is declared here and not imported from anywhere because the contract's own
// rule says so: a consumer declares the narrow port it uses, and Go's structural
// interfaces make the service satisfy it without either side saying so. Four
// methods is what a workspace bootstrap actually needs of a substrate.
//
// Declaration is in the list for a reason worth stating. Three fields this use
// case sets — a boot command, labels, and a fractional CPU — are honoured by
// some drivers and not others, and a caller that must degrade reads the
// declaration rather than guessing. See specFor.
type Provisioner interface {
	Provision(ctx context.Context, spec ecosystem.Spec) (ecosystem.Provisioned, error)
	Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error)
	Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error
	Declaration() ecosystem.Declaration
}

// UseCase boots a POSIX workspace environment through the Ecosystems service.
type UseCase struct {
	provisioner Provisioner
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the bootstrap orchestrator backed by provisioner.
func NewUseCase(provisioner Provisioner) *UseCase {
	return &UseCase{provisioner: provisioner}
}
