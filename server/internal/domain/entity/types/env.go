package types

import "braces.dev/errtrace"

// Env identifies a configuration profile, not a delivery result or deployment target.
type Env string

const (
	EnvDev Env = "dev"
	EnvStage Env = "stage"
	EnvProd Env = "prod"
	EnvTest Env = "test"
)

// NewEnv rejects unknown profiles before configuration files are selected.
func NewEnv(value string) (Env, error) {
	env := Env(value)
	switch env {
	case EnvDev, EnvStage, EnvProd, EnvTest:
		return env, nil
	default:
		return "", errtrace.New("environment must be dev, stage, prod or test")
	}
}

// Decode applies the same profile rules to environment variables.
func (e *Env) Decode(value string) error {
	env, err := NewEnv(value)
	if err != nil {
		return errtrace.Wrap(err)
	}
	*e = env

	return nil
}

func (e Env) String() string { return string(e) }
