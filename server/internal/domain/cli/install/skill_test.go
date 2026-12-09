package install

import (
	"bytes"
	"os"
	"testing"
)

// The embedded skill is a copy of docs/SKILL.md; make build and make dist refresh it.
func TestEmbeddedSkillMatchesDocs(t *testing.T) {
	docs, err := os.ReadFile("../../../../../docs/SKILL.md")
	if err != nil {
		t.Skip("docs/SKILL.md is not part of this checkout")
	}
	if !bytes.Equal(docs, embeddedSkill) {
		t.Fatal("server/internal/domain/cli/install/skill/SKILL.md differs from docs/SKILL.md; run make build")
	}
}
