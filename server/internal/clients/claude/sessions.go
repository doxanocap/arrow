package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
)

// liveSession is an entry of Claude Code's session registry. Claude writes one
// file per running process and removes it on exit.
type liveSession struct {
	PID        int    `json:"pid"`
	SessionID  string `json:"sessionId"`
	SocketPath string `json:"messagingSocketPath"`
}

// liveSocket returns the inbox socket of a running process of the session.
func (c *Client) liveSocket(sessionID string) (string, bool) {
	files, _ := filepath.Glob(filepath.Join(c.sessionsDir, "*.json"))
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var entry liveSession
		if json.Unmarshal(data, &entry) != nil || entry.SessionID != sessionID {
			continue
		}
		// A crashed process leaves its entry behind.
		if entry.SocketPath != "" && syscall.Kill(entry.PID, 0) == nil {
			return entry.SocketPath, true
		}
	}
	return "", false
}
