package nutclient

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
)

var (
	// ErrInvalidArgument: a name or value that cannot be written on a protocol line.
	ErrInvalidArgument = errors.New("invalid argument for the NUT protocol")
	// ErrNoCredentials: the request needs a NUT user and none is configured.
	ErrNoCredentials = errors.New("no NUT user configured")
	// ErrProtocol: the server does not answer like upsd.
	ErrProtocol = errors.New("the server does not answer like upsd")
)

func protocolError(detail string) error { return &detailedProtocolError{detail} }

type detailedProtocolError struct{ detail string }

func (e *detailedProtocolError) Error() string { return ErrProtocol.Error() + ": " + e.detail }
func (e *detailedProtocolError) Unwrap() error { return ErrProtocol }

// ServerError is an "ERR <code>" answer.
type ServerError struct{ Code string }

func (e *ServerError) Error() string { return "upsd refused the request: " + e.Code }

// UncertainError: the request was sent and no usable answer came back. The UPS
// may have executed it, so it must not be sent again blindly.
type UncertainError struct{ err error }

func (e *UncertainError) Error() string { return "outcome unknown: " + e.err.Error() }
func (e *UncertainError) Unwrap() error { return e.err }

// answerError returns the error carried by an answer, if any.
func answerError(line string) error {
	rest, ok := strings.CutPrefix(line, "ERR ")
	if !ok {
		return nil
	}
	code, _, _ := strings.Cut(rest, " ")
	// A code is an upper-case word: anything else is not repeated to the caller.
	if code == "" || len(code) > 40 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" {
		return protocolError("unexpected error code")
	}
	return &ServerError{Code: code}
}

// Reason is a stable word for what went wrong, used by the interface.
type Reason string

const (
	ReasonTimeout       Reason = "timeout"
	ReasonRefused       Reason = "refused"
	ReasonDNS           Reason = "dns"
	ReasonUnreachable   Reason = "unreachable"
	ReasonNotNUT        Reason = "not_nut"
	ReasonAccessDenied  Reason = "access_denied"
	ReasonNoCredentials Reason = "no_credentials"
	ReasonRejected      Reason = "rejected"
)

// ReasonOf classifies an error returned by this package.
func ReasonOf(err error) Reason {
	var (
		se  *ServerError
		dns *net.DNSError
		ne  net.Error
	)
	switch {
	case errors.Is(err, ErrNoCredentials):
		return ReasonNoCredentials
	case errors.Is(err, ErrProtocol):
		return ReasonNotNUT
	case errors.As(err, &se):
		switch se.Code {
		case "ACCESS-DENIED", "INVALID-USERNAME", "INVALID-PASSWORD", "USERNAME-REQUIRED", "PASSWORD-REQUIRED":
			return ReasonAccessDenied
		}
		return ReasonRejected
	case errors.As(err, &dns):
		return ReasonDNS
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return ReasonTimeout
	case errors.Is(err, syscall.ECONNREFUSED):
		return ReasonRefused
	default:
		return ReasonUnreachable
	}
}
