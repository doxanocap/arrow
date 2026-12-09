package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/doxanocap/arrow/server/internal/domain/cli/home"
)

// onboarding walks the owner through the installation one check at a time,
// then asks once about Telegram. A missing client is a warning, never a stop.
type onboarding struct {
	step int
}

type onboardingCheck struct {
	label  string
	ok     bool
	detail string
}

func (w *workspace) startOnboarding() { w.onboard = &onboarding{} }

func (w *workspace) onboardingChecks() []onboardingCheck {
	server := onboardingCheck{label: "Server", ok: w.directoryError == "", detail: "running · " + home.LocalConnection()}
	if !server.ok {
		server.detail = "unavailable: " + w.directoryError + ". The window shows data once it is up."
	}
	return []onboardingCheck{
		server,
		skillCheck(),
		builtinCheck(w, "Claude", "arrow-claude"),
		builtinCheck(w, "Codex", "arrow-codex"),
	}
}

// skillCheck looks for the arrow skill in each agent client present on this Mac.
func skillCheck() onboardingCheck {
	check := onboardingCheck{label: "Skill arrow"}
	arrowDir, err := os.UserHomeDir()
	if err != nil {
		check.detail = "home folder not available"
		return check
	}
	var found, missing []string
	for _, client := range []struct{ name, dir string }{{"Claude", ".claude"}, {"Codex", ".codex"}} {
		if _, err := os.Stat(filepath.Join(arrowDir, client.dir)); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(arrowDir, client.dir, "skills", "arrow", "SKILL.md")); err == nil {
			found = append(found, client.name)
		} else {
			missing = append(missing, client.name)
		}
	}
	switch {
	case len(found) > 0 && len(missing) == 0:
		check.ok, check.detail = true, "installed in "+strings.Join(found, " and ")
	case len(found) > 0:
		check.ok, check.detail = true, "installed in "+strings.Join(found, " and ")+"; missing in "+strings.Join(missing, " and ")+" · arrow update"
	default:
		check.detail = "not found · run arrow update"
	}
	return check
}

func builtinCheck(w *workspace, name, key string) onboardingCheck {
	check := onboardingCheck{label: name}
	switch state := builtinState(w.status, key); {
	case state == "available":
		check.ok, check.detail = true, key+" is ready for requests"
	case state == "":
		check.detail = "the server did not report " + key
	default:
		check.detail = key + " " + state + ". Arrow works without it."
	}
	return check
}

// onboardingNext advances one check; past the checks it connects Telegram.
func (w *workspace) onboardingNext(ctx context.Context) {
	if w.onboard.step < len(w.onboardingChecks()) {
		w.onboard.step++
		return
	}
	w.onboard = nil
	w.openTelegram(ctx)
}

// onboardingLater closes the first run on Home; Telegram stays in Settings.
func (w *workspace) onboardingLater(ctx context.Context) {
	w.onboard = nil
	w.openTab(ctx, tabHome)
}

func (v workspaceView) onboardingBody(w *workspace) (workspaceBody, []workspaceHint) {
	col := newColumn(nil)
	col.add(v.paint(inkAccent, "Arrow · first start"), "")

	checks := w.onboardingChecks()
	step := w.onboard.step
	for i, check := range checks {
		if i > step {
			break
		}
		mark, ink := "✓ ", inkGood
		if !check.ok {
			mark, ink = "! ", inkWaiting
		}
		label := padRight(check.label, 14)
		if i == step {
			label = v.paint(inkTitle, label)
		}
		col.add(v.paint(ink, mark) + label + v.paint(inkMuted, fitText(check.detail, v.width-16)))
	}
	for i := step + 1; i <= len(checks); i++ {
		name := "Telegram"
		if i < len(checks) {
			name = checks[i].label
		}
		col.add(v.paint(inkDim, "○ "+name))
	}

	if step < len(checks) {
		return workspaceBody{left: col}, []workspaceHint{{key: "Enter", label: "next", main: true}, {key: "Esc", label: "skip"}}
	}
	col.add("", v.paint(inkTitle, "Connect Telegram?"))
	col.add(v.paintAll(inkMuted, flowText("You can write to the master from your phone. Arrow works without it too; you can connect it later in Settings.", v.width))...)
	return workspaceBody{left: col}, []workspaceHint{{key: "Enter", label: "connect", main: true}, {key: "Esc", label: "later"}}
}
