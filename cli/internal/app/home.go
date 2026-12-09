package app

import (
	"errors"
	"os"
	"path/filepath"
)

// Set by the release build with -ldflags -X; a plain go build reports "dev".
var (
	clientVersion = "dev"
	clientCommit  = ""
	clientBuilt   = ""
	// clientSource is where arrow update looks for releases when ARROW_SOURCE is
	// not set. Only deploy/dist.sh sets it; a development build has none.
	clientSource = ""
)

const (
	defaultHost = "127.0.0.1"
	defaultPort = "8090"
)

// arrowHome is the folder with config.env, data and logs. ARROW_HOME moves it.
func arrowHome() (string, error) {
	if home := os.Getenv("ARROW_HOME"); home != "" {
		if !filepath.IsAbs(home) {
			return "", errors.New("ARROW_HOME должен быть абсолютным путём")
		}
		return filepath.Clean(home), nil
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("домашняя папка пользователя не найдена")
	}
	return filepath.Join(user, ".arrow"), nil
}

// configPath is the install-level config.env inside the Arrow home.
func configPath() (string, error) {
	home, err := arrowHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "config.env"), nil
}

// localConnection resolves the server address from config.env. A missing or
// unreadable file leaves the default address, so the window still opens and
// reports the server as unavailable.
func localConnection() string {
	values, _ := readConfig()
	host, port := values["HOST"], values["PORT"]
	if host == "" {
		host = defaultHost
	}
	if port == "" {
		port = defaultPort
	}
	return "http://" + host + ":" + port
}

// ownerToken is the installation token; the window acts with it as the owner.
func ownerToken() string {
	values, _ := readConfig()
	return values["TOKEN"]
}
