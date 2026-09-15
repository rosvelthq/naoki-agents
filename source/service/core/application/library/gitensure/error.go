package gitensure

import "fmt"

// Error is a stable detect/update failure with optional CTA for enqueue.
type Error struct {
	Code    Code
	Message string
	CTA     string
	Paths   []string // conflict paths when CodeMergeConflict
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.CTA != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.CTA)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// AsError returns e when err is *Error.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		return e
	}
	return nil
}

func behindError(behind int, base, head string) *Error {
	msg := fmt.Sprintf("branch %q is %d commit(s) behind %q", head, behind, base)
	if behind <= 0 {
		msg = fmt.Sprintf("branch %q is behind %q", head, base)
	}
	return &Error{
		Code:    CodeBranchBehind,
		Message: msg,
		CTA:     CTAEnqueueJob,
	}
}
