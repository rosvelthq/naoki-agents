// Package naokifilepipeline holds shared typed errors for the NAOKIFILE
// evaluate/build/commit/smoke path so agent feedback can classify with
// errors.Is without usecase→usecase imports.
package naokifilepipeline

import "errors"

var (
	ErrParse   = errors.New("parse error")
	ErrMarshal = errors.New("marshal error")
	ErrInvalid = errors.New("naokifile: invalid")
	ErrExists  = errors.New("naokifile: exists check")
	ErrBuild   = errors.New("naokifile: build")
	ErrVerify  = errors.New("naokifile: verify")
	ErrPublish = errors.New("naokifile: publish")
	ErrSmoke   = errors.New("smoke failed")
)
