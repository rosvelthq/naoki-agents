package ecosystem

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// A Code is part of the contract, not a detail of one implementation. It has
// to survive serialization: a caller on the other side of the network must be
// able to tell "this driver cannot do that" from "that ecosystem is gone", and
// an HTTP status cannot say which.
//
// These map onto the sentinels the in-process port already uses
// (services/ecosystem/internal/pod), so step 05 translates instead of inventing:
//
//	CodeUnsupported  ErrToolUnsupported
//	CodeNotFound     ErrPodNotFound, ErrImageNotFound
//	CodeInvalid      ErrEcosystemIDRequiredForBridge, NetMode.Validate
//	CodeConflict     HTTP 409 (today: apiError.StatusCode)
//	CodeExhausted    ErrResourceExhausted
//	CodeUnavailable  ErrDriverUnavailable, ErrEcosystemDisconnected
//	CodeInternal     ErrInfrastructure
//
// Callers branch on NotFound, Conflict, Unsupported and Exhausted today. The
// port distinguishes ErrImageNotFound from ErrPodNotFound and
// ErrEcosystemDisconnected from ErrDriverUnavailable, but no caller branches
// on either distinction, so this list does not either.
type Code string

const (
	// CodeUnauthenticated means node API credentials are missing or invalid.
	CodeUnauthenticated Code = "UNAUTHENTICATED"

	// CodeUnsupported is a capability this driver does not have. The request
	// was well formed; another driver could serve it.
	CodeUnsupported Code = "UNSUPPORTED"

	// CodeNotFound is a ref the driver does not know. For a reconciler this is
	// an answer, not a failure.
	CodeNotFound Code = "NOT_FOUND"

	// CodeInvalid is a malformed request, or one asking for a granularity no
	// driver on this protocol can express — sub-MiB memory, sub-minute TTL.
	// Retrying it unchanged cannot help, and neither can retrying it elsewhere.
	// When another driver *could* serve the same spec, the answer is
	// CodeUnsupported and a capability names what is missing.
	CodeInvalid Code = "INVALID"

	// CodeConflict is the ecosystem already existing. It is not a failure to
	// recover from blindly: the caller reads it back and adopts it, which is
	// what the current adapter does on HTTP 409
	// (microvm/group.go: environmentAlreadyAccepted). The bundled nknode never
	// answers 409 today — the branch is there for a node that does — so this
	// code exists to give that branch something to read, not because the
	// protocol produces it yet.
	CodeConflict Code = "CONFLICT"

	// CodeExhausted is a well formed request the driver has no room for right
	// now. Retrying later can succeed.
	CodeExhausted Code = "EXHAUSTED"

	// CodeUnavailable is the driver itself being unreachable or shut down.
	// Nothing is known about the request's effect.
	CodeUnavailable Code = "UNAVAILABLE"

	// CodeInternal is a failure the driver cannot classify. Callers must not
	// branch on it beyond giving up.
	CodeInternal Code = "INTERNAL"
)

// Error is the contract's error. Op names the operation that failed
// ("Provision", "Exec") so a message read in a log says where it came from.
type Error struct {
	Code    Code
	Op      string
	Message string

	// Cause is the local error this wrapped, when there was one. It does not
	// cross the network: only Code, Op and Message do.
	Cause error

	// fromStatus records that Code was inferred from an HTTP status because the
	// body carried none — an older driver, or a proxy answering in its place.
	// Read it through CodeFromStatus.
	fromStatus bool
}

// CodeFromStatus reports whether Code was inferred from an HTTP status because
// the response body carried none.
//
// A driver needs this where one status answers two different questions: on this
// protocol a 404 means "no such tool" and also "no such ecosystem", and only
// the body's code separates them. Against a node that sends no code there is
// nothing to separate them with, and a driver has to say so rather than pick.
//
// Callers branch on Code. This is for drivers deciding how much to trust it.
func (e *Error) CodeFromStatus() bool { return e != nil && e.fromStatus }

func (e *Error) Error() string {
	op := e.Op
	if op == "" {
		op = "ecosystem"
	}
	if e.Message == "" {
		return fmt.Sprintf("%s: %s", op, string(e.Code))
	}
	return fmt.Sprintf("%s: %s: %s", op, string(e.Code), e.Message)
}

// Unwrap exposes the local cause to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }

// Errorf builds an Error. Use it everywhere a driver fails, so every failure
// carries a code even when nobody has looked at it yet.
func Errorf(code Code, op, format string, args ...any) *Error {
	return &Error{Code: code, Op: op, Message: fmt.Sprintf(format, args...)}
}

// Wrap attaches a code and an operation to a local error. The message is the
// cause's, which keeps driver detail without inventing a second sentence.
func Wrap(code Code, op string, cause error) *Error {
	if cause == nil {
		return nil
	}
	return &Error{Code: code, Op: op, Message: cause.Error(), Cause: cause}
}

// IsCode reports whether err carries code, at any depth. This is the only
// supported way to branch on a failure — never compare messages, and never
// compare against a driver's own sentinel.
func IsCode(err error, code Code) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Code == code
	}
	return false
}

// CodeOf returns the code err carries, or "" when it carries none.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// WireError is how an Error crosses the network on a non-2xx response. It is
// not the only place a code travels: nknode answers a failed provision with
// HTTP 202 and a body whose status field says "failed", so WireEcosystem,
// WireUnit and WireExecResult each carry a Code of their own. Any of them
// missing it reads as CodeInternal.
//
// The code is what makes IsCode work on the far side, which an HTTP status
// alone cannot do — and on the 202 path there is no failing status to read at
// all.
//
// Op is deliberately absent: the receiver knows which call it made, and a
// field on the wire that nothing produces today would be frozen into the
// fixtures for no reader.
//
// Changing these JSON names is a breaking protocol change, and the golden
// fixtures in testdata/ are there to make that impossible to do by accident.
type WireError struct {
	Code Code `json:"code"`

	// Message serializes as "error" because that is the field every error body
	// nknode writes already uses (map[string]string{"error": ...}). Keeping the
	// name means the node adds a field instead of renaming one, which is the
	// difference between an additive change and a breaking one.
	Message string `json:"error,omitempty"`
}

// Err rebuilds an Error from the wire, labelled with the operation the caller
// made. An unknown, missing or misspelled code becomes CodeInternal: a caller
// must never read a typo, or an older driver, as a code it knows.
func (w WireError) Err(op string) *Error {
	code := w.Code
	switch code {
	case CodeUnauthenticated, CodeUnsupported, CodeNotFound, CodeInvalid, CodeConflict, CodeExhausted, CodeUnavailable, CodeInternal:
	default:
		code = CodeInternal
	}
	return &Error{Code: code, Op: op, Message: w.Message}
}

// Wire converts an Error for transport, dropping the local cause and the
// operation label.
func (e *Error) Wire() WireError {
	return WireError{Code: e.Code, Message: e.Message}
}

// ErrorFromResponse builds the error a non-2xx response describes: the body's
// code when it has one, the HTTP status as a fallback when it does not, and the
// body's text as the message either way.
//
// It lives here, next to the codes, because every driver that speaks this
// protocol needs exactly this decision and none of them should be writing their
// own copy of the code table to make it. A driver that did would drift the day
// a code is added, and drift silently, because an unrecognized code reads as
// CodeInternal by design.
func ErrorFromResponse(op string, status int, payload []byte) *Error {
	var wire WireError
	if err := json.Unmarshal(payload, &wire); err != nil {
		wire = WireError{}
	}
	inferred := wire.Code == ""
	if inferred {
		wire.Code = CodeForStatus(status)
	}
	if strings.TrimSpace(wire.Message) == "" {
		wire.Message = strings.TrimSpace(string(payload))
	}
	if wire.Message == "" {
		wire.Message = http.StatusText(status)
	}
	out := wire.Err(op)
	out.fromStatus = inferred
	return out
}
