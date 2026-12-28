package registry

import (
	"errors"
	"fmt"
	"net/http"
)

// The ways a registry can fail to answer. Every error of this package matches
// exactly one of them with errors.Is.
var (
	ErrNotFound     = errors.New("not found in the registry")
	ErrUnauthorized = errors.New("registry refused access")
	ErrRateLimited  = errors.New("registry rate limit reached")
	ErrUnavailable  = errors.New("registry unavailable")
)

func statusError(status int, what string) error {
	kind := ErrUnavailable
	switch status {
	case http.StatusNotFound:
		kind = ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		kind = ErrUnauthorized
	case http.StatusTooManyRequests:
		kind = ErrRateLimited
	}
	return fmt.Errorf("%w: status %d for %s", kind, status, what)
}

func unavailable(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrUnavailable}, args...)...)
}
