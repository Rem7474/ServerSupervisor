// Package apperr defines typed application errors so the service layer can express
// failure *semantics* (not found / validation / conflict / …) independently of
// HTTP, and handlers can translate them uniformly. It carries a stable machine
// code alongside the human message; the HTTP layer renders both (the message
// keeps the existing `{"error": "..."}` shape for backward compatibility and adds
// a `code` field). apperr imports nothing framework-specific on purpose.
package apperr

import "errors"

// Error is a domain error with a stable code and an HTTP status.
type Error struct {
	Code       string // machine-readable: not_found | validation | conflict | forbidden | unauthorized | internal
	Message    string // human-facing message (unchanged from the previous gin.H{"error": …}); fallback when I18nKey is empty
	I18nKey    string // optional: a stable key into ErrorCatalog, e.g. CodeNodeNotFound — lets respondError render a message in the caller's language instead of Message
	Params     map[string]string // optional: {name} placeholders substituted into the catalog message (see GetMessage)
	HTTPStatus int
	wrapped    error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.wrapped }

// I18n attaches a stable catalog key (+ optional interpolation params) to an
// error, so respondError renders a localized message instead of Message.
// Chainable: apperr.BadGateway(msg).I18n(CodeGitProviderNotFound, nil).
func (e *Error) I18n(key string, params map[string]string) *Error {
	e.I18nKey = key
	e.Params = params
	return e
}

// NotFound — the requested resource does not exist (404).
func NotFound(msg string) *Error { return &Error{Code: "not_found", Message: msg, HTTPStatus: 404} }

// Validation — the request was malformed or failed validation (400).
func Validation(msg string) *Error { return &Error{Code: "validation", Message: msg, HTTPStatus: 400} }

// Conflict — the request conflicts with current state, e.g. a duplicate (409).
func Conflict(msg string) *Error { return &Error{Code: "conflict", Message: msg, HTTPStatus: 409} }

// ConfirmationRequired — the request is valid but risky: repeating it with an
// explicit confirmation is accepted (409, its own code).
func ConfirmationRequired(msg string) *Error {
	return &Error{Code: "confirmation_required", Message: msg, HTTPStatus: 409}
}

// Forbidden — authenticated but not allowed (403).
func Forbidden(msg string) *Error { return &Error{Code: "forbidden", Message: msg, HTTPStatus: 403} }

// Unauthorized — authentication required or failed (401).
func Unauthorized(msg string) *Error {
	return &Error{Code: "unauthorized", Message: msg, HTTPStatus: 401}
}

// TooManyRequests — the caller is rate-limited / brute-force-blocked (429).
func TooManyRequests(msg string) *Error {
	return &Error{Code: "too_many_requests", Message: msg, HTTPStatus: 429}
}

// BadGateway — an upstream dependency (e.g. the Proxmox VE API) failed; the
// message carries the upstream error (502).
func BadGateway(msg string) *Error {
	return &Error{Code: "bad_gateway", Message: msg, HTTPStatus: 502}
}

// Failed — the operation failed for a reason worth surfacing verbatim (500),
// e.g. an external-dependency diagnostic (SMTP/ntfy connectivity test) where the
// message itself is the useful result. Unlike Internal it keeps the human message.
func Failed(msg string) *Error { return &Error{Code: "failed", Message: msg, HTTPStatus: 500} }

// Internal wraps an unexpected error as a 500 with a generic message; the cause is
// preserved via Unwrap for logging.
func Internal(err error) *Error {
	return &Error{Code: "internal", Message: "internal server error", HTTPStatus: 500, wrapped: err}
}

// From returns err as an *Error if it already is one (anywhere in its chain),
// otherwise it wraps it as Internal. Handlers use this so any error — typed or
// not — renders consistently.
func From(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err)
}
