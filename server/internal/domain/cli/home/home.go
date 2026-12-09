package home

import (
	"errors"
	"os"
	"path/filepath"
)

// Set by the release build with -ldflags -X; a plain go build reports "dev".
var (
	ClientVersion = "dev"
	ClientCommit  = ""
	ClientBuilt   = ""
	// ClientSource is where arrow update looks for releases when ARROW_SOURCE is
	// not set. Only deploy/dist.sh sets it; a development build has none.
	ClientSource = ""
)

const (
	DefaultHost = "127.0.0.1"
	DefaultPort = "8090"
)

// ArrowHome is the folder with config.env, data and logs. ARROW_HOME moves it.
func ArrowHome() (string, error) {
	if home := os.Getenv("ARROW_HOME"); home != "" {
		if !filepath.IsAbs(home) {
			return "", errors.New("ARROW_HOME must be an absolute path")
		}
		return filepath.Clean(home), nil
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("user home folder not found")
	}
	return filepath.Join(user, ".arrow"), nil
}

// configPath is the install-level config.env inside the Arrow home.
func configPath() (string, error) {
	home, err := ArrowHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "config.env"), nil
}

// LocalConnection resolves the server address from config.env. A missing or
// unreadable file leaves the default address, so the window still opens and
// reports the server as unavailable.
func LocalConnection() string {
	values, _ := ReadConfig()
	host, port := values["HOST"], values["PORT"]
	if host == "" {
		host = DefaultHost
	}
	if port == "" {
		port = DefaultPort
	}
	return "http://" + host + ":" + port
}

// OwnerToken is the installation token; the window acts with it as the owner.
func OwnerToken() string {
	values, _ := ReadConfig()
	return values["TOKEN"]
}
