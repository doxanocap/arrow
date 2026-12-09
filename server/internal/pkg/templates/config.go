package templates

import (
	"bytes"
	"io"
	"os"

	"braces.dev/errtrace"
	"gopkg.in/yaml.v3"

	arrowserver "github.com/doxanocap/arrow/server"
)

// Load reads templates from the file at path, or the embedded defaults when
// path is empty. Unknown keys are rejected.
func Load(path string) (Template, error) {
	var reader io.Reader = bytes.NewReader(arrowserver.DefaultTemplates)
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return Template{}, errtrace.Wrap(err)
		}
		defer file.Close()
		reader = file
	}

	decoder := yaml.NewDecoder(reader)
	decoder.KnownFields(true)

	var template Template
	if err := decoder.Decode(&template); err != nil {
		return Template{}, errtrace.Wrap(err)
	}

	return template, nil
}
