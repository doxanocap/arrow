package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"

	"braces.dev/errtrace"
	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"

	"github.com/doxanocap/arrow/server/internal/domain/entity/types"
)

// InitConfig selects a profile and prints only explicitly safe Stringer fields.
func InitConfig() (*Config, error) {
	selected := flag.String("env", "dev", "configuration profile: dev, stage, prod or test")
	flag.Parse()

	env, err := types.NewEnv(*selected)
	if err != nil {
		return nil, errtrace.Wrap(err)
	}
	path := ".env"
	if env != types.EnvDev {
		path = "." + env.String() + ".env"
	}
	if err := godotenv.Load(path); err != nil && !os.IsNotExist(err) {
		return nil, errtrace.New("load env file failed")
	}

	cfg := new(Config)
	if err := envconfig.Process("", cfg); err != nil {
		return nil, errtrace.Wrap(err)
	}
	if err := cfg.Telegram.Validate(); err != nil {
		return nil, errtrace.Wrap(err)
	}

	if err := printStringFields(cfg); err != nil {
		return nil, errtrace.Wrap(err)
	}

	return cfg, nil
}

// MasterCWD is the folder of the built-in agents: stateDir, or the working directory when empty.
func MasterCWD(stateDir string) (types.CWD, error) {
	path := stateDir
	if path == "" {
		var err error
		path, err = os.Getwd()
		if err != nil {
			return types.CWD{}, errtrace.Wrap(err)
		}
	}

	return types.ParseCWD(path)
}

func printStringFields(v any) error {
	rv := reflect.ValueOf(v).Elem()
	rt := rv.Type()
	fields := make(map[string]string)
	for i := 0; i < rv.NumField(); i++ {
		field := rv.Field(i)
		if !field.CanInterface() || (field.Kind() == reflect.Pointer && field.IsNil()) {
			continue
		}
		if value, ok := field.Interface().(fmt.Stringer); ok {
			fields[strings.ToLower(rt.Field(i).Name)] = safeStringField(value.String())
		}
	}

	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return errtrace.Wrap(err)
	}
	_, err = fmt.Fprintln(os.Stderr, string(data))

	return errtrace.Wrap(err)
}

func safeStringField(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.User == nil {
		return value
	}
	if _, ok := parsed.User.Password(); ok {
		parsed.User = url.UserPassword(parsed.User.Username(), "xxxxx")
	}

	return parsed.String()
}
