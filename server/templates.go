// Package server holds the files embedded into the Arrow binary.
package server

import _ "embed"

// DefaultTemplates is templates.yaml, used when no override path is given.
//
//go:embed templates.yaml
var DefaultTemplates []byte
