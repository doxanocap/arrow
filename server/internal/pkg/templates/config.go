package templates

import (
	"os"

	"braces.dev/errtrace"
	"github.com/kelseyhightower/envconfig"
	"gopkg.in/yaml.v3"
)

// InitTemplate loads templates from TEMPLATES_PATH. Unknown keys are rejected.
func InitTemplate() (Template, error) {
	var location source
	if err := envconfig.Process("", &location); err != nil {
		return Template{}, errtrace.Wrap(err)
	}

	file, err := os.Open(location.Path)
	if err != nil {
		return Template{}, errtrace.Wrap(err)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)

	var template Template
	if err := decoder.Decode(&template); err != nil {
		return Template{}, errtrace.Wrap(err)
	}

	return template, nil
}
