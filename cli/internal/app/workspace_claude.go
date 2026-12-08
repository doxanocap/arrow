package app

import (
	"encoding/hex"
	"strings"
)

func isClaudeUUID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	digits := strings.ReplaceAll(id, "-", "")
	if len(digits) != 32 || digits == strings.Repeat("0", 32) {
		return false
	}
	_, err := hex.DecodeString(digits)
	return err == nil
}
