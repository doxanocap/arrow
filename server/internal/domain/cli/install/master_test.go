package install

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestProjectDirName(t *testing.T) {
	if got := projectDirName("/Users/me/.arrow"); got != "-Users-me--arrow" {
		t.Fatalf("got %q", got)
	}
}

func TestHasTranscriptAndLive(t *testing.T) {
	dir := t.TempDir()
	cwd := "/Users/me/.arrow"
	id := "427daf55-d722-47ed-914b-9c4f8a719935"
	if hasTranscript(dir, cwd, id) {
		t.Fatal("no transcript yet")
	}
	project := filepath.Join(dir, "projects", projectDirName(cwd))
	_ = os.MkdirAll(project, 0o755)
	_ = os.WriteFile(filepath.Join(project, id+".jsonl"), nil, 0o600)
	if !hasTranscript(dir, cwd, id) {
		t.Fatal("transcript exists")
	}

	_ = os.MkdirAll(filepath.Join(dir, "sessions"), 0o755)
	self := os.Getpid()
	_ = os.WriteFile(filepath.Join(dir, "sessions", "a.json"), []byte(`{"pid":`+strconv.Itoa(self)+`,"sessionId":"`+id+`","kind":"interactive"}`), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "sessions", "b.json"), []byte(`{"pid":999999,"sessionId":"`+id+`","kind":"interactive"}`), 0o600)
	live := liveProcesses(dir, id)
	if len(live) != 1 || !live[0].Interactive || live[0].PID != self {
		t.Fatalf("live = %+v", live)
	}
}

func TestNewSessionID(t *testing.T) {
	id, err := newSessionID()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("id %q err %v", id, err)
	}
}
