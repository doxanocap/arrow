package errs

import (
	"bytes"
	"encoding/json"
	"errors"

	"braces.dev/errtrace"
)

type HTTPError struct {
	StatusCode int    `json:"-"`
	RequestID  string `json:"request_id,omitempty"`
	Message    string `json:"message"`

	PublicError string `json:"public_error,omitempty"`
	privateErrs []error
}

func NewHTTPError(statusCode int, message string) *HTTPError {
	return &HTTPError{
		StatusCode: statusCode,
		Message:    message,
	}
}

func (e *HTTPError) Error() string {
	return e.Message
}

func (e *HTTPError) WithRequestID(requestID string) *HTTPError {
	if e == nil {
		return nil
	}
	e.RequestID = requestID
	return e
}

func (e *HTTPError) WithPrivateErrs(privateErrs ...error) *HTTPError {
	if e == nil {
		return nil
	}
	e.privateErrs = append(e.privateErrs, privateErrs...)
	return e
}

type ErrorFormatted struct {
	Public  string   `json:"public,omitempty"`
	Private []string `json:"private,omitempty"`
}

func UnwrapFormatted(err error) string {
	if err == nil {
		return ""
	}

	ef := &ErrorFormatted{}

	httpErr := &HTTPError{}
	if errors.As(err, &httpErr) {
		ef.Public = err.Error()
		ef.Private = make([]string, len(httpErr.privateErrs))
		for i, err := range httpErr.privateErrs {
			ef.Private[i] = errtrace.FormatString(err)
		}
	} else {
		ef.Private = []string{errtrace.FormatString(err)}
	}

	buf := bytes.NewBuffer(nil)
	_ = json.NewEncoder(buf).Encode(ef)
	return buf.String()
}
