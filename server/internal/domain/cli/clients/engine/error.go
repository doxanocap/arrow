package engine

// Error exposes safe transport/status metadata. The raw cause may contain a
// URL or request details, so Error never includes it in its public message.
type Error struct {
	Kind        string
	Message     string
	StatusCode  int
	RequestID   string
	PublicError string
	Dispatched  bool
	cause       error
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.cause
}
