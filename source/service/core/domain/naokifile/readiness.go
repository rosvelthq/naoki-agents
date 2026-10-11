package naokifile

// DocumentReadiness is the derived document projection for a scope.
type DocumentReadiness string

const (
	DocumentMissing DocumentReadiness = "MISSING"
	DocumentValid   DocumentReadiness = "VALID"
	DocumentStale   DocumentReadiness = "STALE"
)

// ImageReadiness is the derived OCI image projection for a scope.
type ImageReadiness string

const (
	ImageMissing  ImageReadiness = "MISSING"
	ImageQueued   ImageReadiness = "QUEUED"
	ImageBuilding ImageReadiness = "BUILDING"
	ImageReady    ImageReadiness = "READY"
	ImageFailed   ImageReadiness = "FAILED"
	ImageStale    ImageReadiness = "STALE"
)

// SmokeReadiness is the derived smoke projection for a scope.
type SmokeReadiness string

const (
	SmokeNotConfigured          SmokeReadiness = "NOT_CONFIGURED"
	SmokeQueued                 SmokeReadiness = "QUEUED"
	SmokeRunning                SmokeReadiness = "RUNNING"
	SmokePassed                 SmokeReadiness = "PASSED"
	SmokeFailed                 SmokeReadiness = "FAILED"
	SmokeAwaitingConfiguration  SmokeReadiness = "AWAITING_CONFIGURATION"
	SmokeStale                  SmokeReadiness = "STALE"
)

// OverallReadiness is the closed overall badge for Lab/UI.
type OverallReadiness string

const (
	OverallMissing                OverallReadiness = "MISSING"
	OverallDraft                  OverallReadiness = "DRAFT"
	OverallQueued                 OverallReadiness = "QUEUED"
	OverallEvaluating             OverallReadiness = "EVALUATING"
	OverallAwaitingApproval       OverallReadiness = "AWAITING_APPROVAL"
	OverallAwaitingConfiguration  OverallReadiness = "AWAITING_CONFIGURATION"
	OverallFailed                 OverallReadiness = "FAILED"
	OverallReady                  OverallReadiness = "READY"
	OverallStale                  OverallReadiness = "STALE"
)

// RequiredAction is a closed UI action code.
type RequiredAction string

const (
	ActionCreateDraft         RequiredAction = "CREATE_DRAFT"
	ActionFixDiagnostics      RequiredAction = "FIX_DIAGNOSTICS"
	ActionConfigureVariables  RequiredAction = "CONFIGURE_VARIABLES"
	ActionEvaluate            RequiredAction = "EVALUATE"
	ActionReviewProposal      RequiredAction = "REVIEW_PROPOSAL"
	ActionWait                RequiredAction = "WAIT"
	ActionRetryBuild          RequiredAction = "RETRY_BUILD"
	ActionRetrySmoke          RequiredAction = "RETRY_SMOKE"
	ActionReviewConflict      RequiredAction = "REVIEW_CONFLICT"
	ActionNone                RequiredAction = "NONE"
)

// Readiness is a derived projection — never written by UI.
type Readiness struct {
	Document       DocumentReadiness
	Image          ImageReadiness
	Smoke          SmokeReadiness
	Overall        OverallReadiness
	RequiredAction RequiredAction
}

// ReadyDerivationInput is the evidence used to compute overall READY (D-NFL-06).
type ReadyDerivationInput struct {
	HeadValid           bool
	ImageSucceeded      bool
	HasCheckScript      bool
	SmokePassed         bool
	SmokeNotConfigured  bool
	IdentityUnchanged   bool // branch head, draft head, runtime config revision unchanged
	ActiveEvaluation    bool
	AwaitingApproval    bool
	AwaitingConfig      bool
	Failed              bool
	Stale               bool
	HasDraftHead        bool
	HasAnyDocument      bool
}

// DeriveOverall implements D-NFL-06 overall readiness.
func DeriveOverall(in ReadyDerivationInput) OverallReadiness {
	if !in.HasAnyDocument {
		return OverallMissing
	}
	if in.Stale {
		return OverallStale
	}
	if in.AwaitingApproval {
		return OverallAwaitingApproval
	}
	if in.AwaitingConfig {
		return OverallAwaitingConfiguration
	}
	if in.Failed {
		return OverallFailed
	}
	if in.ActiveEvaluation {
		if in.HasDraftHead && !in.ImageSucceeded {
			return OverallQueued
		}
		return OverallEvaluating
	}
	if IsReady(in) {
		return OverallReady
	}
	if in.HasDraftHead {
		return OverallDraft
	}
	return OverallDraft
}

// IsReady reports whether the scope satisfies D-NFL-06.
func IsReady(in ReadyDerivationInput) bool {
	if !in.HeadValid || !in.ImageSucceeded || !in.IdentityUnchanged {
		return false
	}
	if in.HasCheckScript {
		return in.SmokePassed
	}
	return in.SmokeNotConfigured
}

// DeriveRequiredAction picks the primary UI action for the derived readiness.
func DeriveRequiredAction(overall OverallReadiness, in ReadyDerivationInput) RequiredAction {
	switch overall {
	case OverallMissing:
		return ActionCreateDraft
	case OverallAwaitingApproval:
		return ActionReviewProposal
	case OverallAwaitingConfiguration:
		return ActionConfigureVariables
	case OverallQueued, OverallEvaluating:
		return ActionWait
	case OverallFailed:
		if in.HasCheckScript && !in.SmokePassed && in.ImageSucceeded {
			return ActionRetrySmoke
		}
		return ActionRetryBuild
	case OverallStale:
		return ActionEvaluate
	case OverallReady:
		return ActionNone
	case OverallDraft:
		if !in.HeadValid {
			return ActionFixDiagnostics
		}
		return ActionEvaluate
	default:
		return ActionEvaluate
	}
}
