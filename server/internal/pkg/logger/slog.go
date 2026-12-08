package logger

import (
	"io"
	"log/slog"
	"os"

	"braces.dev/errtrace"
)

// SetupLogger installs the process logger and optionally mirrors it to a file.
func SetupLogger(logFile string) error {
	var output io.Writer = os.Stderr
	if logFile != "" {
		file, err := os.OpenFile(logFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return errtrace.Wrap(err)
		}
		output = io.MultiWriter(os.Stderr, file)
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(output, nil)))
	return nil
}
