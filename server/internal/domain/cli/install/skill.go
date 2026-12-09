package install

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

// embeddedSkill is a copy of docs/SKILL.md made by the release build; a test
// keeps the two files identical.
//
//go:embed skill/SKILL.md
var embeddedSkill []byte

type skillTarget struct {
	client string // "claude" or "codex"
	dir    string // client folder, for example ~/.claude
	path   string // installed SKILL.md
}

func skillTargets() []skillTarget {
	user, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var out []skillTarget
	for _, client := range []string{"claude", "codex"} {
		dir := filepath.Join(user, "."+client)
		out = append(out, skillTarget{client: client, dir: dir, path: filepath.Join(dir, "skills", "arrow", "SKILL.md")})
	}
	return out
}

// skillState is "absent", "stale" or "current" for an existing client folder,
// and "no client" when the folder itself is missing.
func (t skillTarget) state() string {
	if info, err := os.Stat(t.dir); err != nil || !info.IsDir() {
		return "no client"
	}
	data, err := os.ReadFile(t.path)
	switch {
	case err != nil:
		return "absent"
	case bytes.Equal(data, embeddedSkill):
		return "current"
	default:
		return "stale"
	}
}

// installSkills writes the embedded skill into each client folder that exists
// and only when the content differs. It returns the clients it changed.
func installSkills() (changed []string, err error) {
	for _, t := range skillTargets() {
		if s := t.state(); s == "no client" || s == "current" {
			continue
		}
		if err := writeFileAtomic(t.path, embeddedSkill, 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, t.client)
	}
	return changed, nil
}

// removeSkills deletes only the arrow skill folder this binary installs.
func removeSkills() []string {
	var removed []string
	for _, t := range skillTargets() {
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		if os.Remove(t.path) == nil {
			_ = os.Remove(filepath.Dir(t.path)) // only when empty: foreign files stay
			removed = append(removed, t.client)
		}
	}
	return removed
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
