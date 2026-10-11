package build

import "naokiagents/service/core/application/library/naokifilepipeline"

// Typed pipeline failures so callers classify with errors.Is instead of
// substring matching on error text.
var (
	ErrInvalid = naokifilepipeline.ErrInvalid
	ErrExists  = naokifilepipeline.ErrExists
	ErrBuild   = naokifilepipeline.ErrBuild
	ErrVerify  = naokifilepipeline.ErrVerify
	ErrPublish = naokifilepipeline.ErrPublish
)
