package errs

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrEntityNotFound = errors.New("not found")
	ErrEntityConflict = errors.New("conflict")
	ErrAgentKeyConflict = fmt.Errorf("%w: agent key already exists", ErrEntityConflict)
	ErrAgentSessionConflict = fmt.Errorf("%w: session is registered to another agent key", ErrEntityConflict)
	ErrDeliveryRejected = errors.New("delivery rejected")
	ErrDeliveryUnknown = errors.New("delivery outcome unknown")
	ErrRecipientNotFound = errors.New("recipient_not_found")
)

func ErrBadRequest() *HTTPError {
	return NewHTTPError(http.StatusBadRequest, "invalid request")
}

func ErrUnauthorized() *HTTPError {
	return NewHTTPError(http.StatusUnauthorized, "unauthorized")
}

func ErrForbidden() *HTTPError {
	return NewHTTPError(http.StatusForbidden, "forbidden")
}

func ErrNotFound() *HTTPError {
	return NewHTTPError(http.StatusNotFound, "not found")
}

func ErrConflict(details ...string) *HTTPError {
	message := "conflict"
	if len(details) != 0 {
		message = strings.Join(details, ", ")
	}
	return NewHTTPError(http.StatusConflict, message)
}
