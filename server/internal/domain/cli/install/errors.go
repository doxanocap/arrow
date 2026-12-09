package install

import (
	"fmt"
	"io"
)

// messageError shows the owner a prepared text and keeps the cause for
// errors.Is and errors.As.
type messageError struct {
	message string
	cause   error
}

func (e *messageError) Error() string { return e.message }

func (e *messageError) Unwrap() error { return e.cause }

// withMessage returns an error that prints message and wraps cause.
func withMessage(cause error, message string) error {
	return &messageError{message: message, cause: cause}
}

// say writes one line to the terminal. Terminal output is not checked: a closed
// terminal leaves nothing to report to. Only the result of arrow cli is checked.
func say(out io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(out, format+"\n", args...)
}
