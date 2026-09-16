package job

import "strings"

// Kind identifies the phase / activity a job represents. The full catalog
// matches flows.en.md. The set is open — no CHECK constraint on the table;
// valid values live here in the Go domain.
type Kind string

const (
	KindEvaluation               Kind = "TICKETS_EVALUATION"
	KindExecution                Kind = "TICKETS_EXECUTION"
	KindDecomposition            Kind = "DECOMPOSITION"
	KindCodeReview               Kind = "CODE_REVIEW"
	KindNaokifileEvaluation      Kind = "NAOKIFILE_EVALUATION"
	KindRepositoryInitialization Kind = "REPOSITORY_INITIALIZATION"
	KindSendEmail                Kind = "SEND_EMAIL"
	KindOutboundCheck            Kind = "OUTBOUND_CHECK"
	KindEnvironmentTeardown      Kind = "ENVIRONMENT_TEARDOWN"
	KindEnvironmentBoot          Kind = "ENVIRONMENT_BOOT"
	KindSupabaseBranchProvision  Kind = "SUPABASE_BRANCH_PROVISION"
	KindBillingSeatSync          Kind = "BILLING_SEAT_SYNC"
	KindGitSyncBase              Kind = "GIT_SYNC_BASE"
	KindTicketActionRun          Kind = "TICKET_ACTION_RUN"
)

func (k Kind) String() string { return string(k) }

// EnqueuePackageName is the jobenqueue subfolder for k (lower case, no underscores).
func (k Kind) EnqueuePackageName() string {
	return strings.ReplaceAll(strings.ToLower(string(k)), "_", "")
}

// IsValid reports whether k is one of the known job kinds.
func (k Kind) IsValid() bool {
	switch k {
	case KindEvaluation, KindExecution, KindDecomposition, KindCodeReview, KindNaokifileEvaluation, KindRepositoryInitialization, KindSendEmail, KindOutboundCheck, KindEnvironmentTeardown, KindEnvironmentBoot, KindSupabaseBranchProvision, KindBillingSeatSync, KindGitSyncBase, KindTicketActionRun:
		return true
	}
	return false
}

// RequiresOrganizationID reports whether queued rows must carry organization_id.
func (k Kind) RequiresOrganizationID() bool {
	return k != KindSendEmail
}

// RequiresQuota reports whether enqueue is blocked when the org is over plan limits.
// Maintenance and billing sync stay allowed so the user can prune or pay.
func (k Kind) RequiresQuota() bool {
	switch k {
	case KindSendEmail, KindBillingSeatSync, KindEnvironmentTeardown:
		return false
	default:
		return k.RequiresOrganizationID()
	}
}
