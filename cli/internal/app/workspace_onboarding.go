package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
	server := onboardingCheck{label: "Сервер", ok: w.directoryError == "", detail: "работает · " + localConnection()}
	if !server.ok {
		server.detail = "недоступен: " + w.directoryError + ". Окно покажет данные, когда он поднимется."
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
	check := onboardingCheck{label: "Скилл arrow"}
	home, err := os.UserHomeDir()
	if err != nil {
		check.detail = "домашняя папка недоступна"
		return check
	}
	var found, missing []string
	for _, client := range []struct{ name, dir string }{{"Claude", ".claude"}, {"Codex", ".codex"}} {
		if _, err := os.Stat(filepath.Join(home, client.dir)); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(home, client.dir, "skills", "arrow", "SKILL.md")); err == nil {
			found = append(found, client.name)
		} else {
			missing = append(missing, client.name)
		}
	}
	switch {
	case len(found) > 0 && len(missing) == 0:
		check.ok, check.detail = true, "установлен в "+strings.Join(found, " и ")
	case len(found) > 0:
		check.ok, check.detail = true, "установлен в "+strings.Join(found, " и ")+"; нет в "+strings.Join(missing, " и ")+" · arrow update"
	default:
		check.detail = "не найден · выполните arrow update"
	}
	return check
}

func builtinCheck(w *workspace, name, key string) onboardingCheck {
	check := onboardingCheck{label: name}
	switch state := builtinState(w.status, key); {
	case state == "доступен":
		check.ok, check.detail = true, key+" готов к поручениям"
	case state == "":
		check.detail = "сервер не сообщил о " + key
	default:
		check.detail = key + " " + state + ". Arrow работает и без него."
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
	col.add(v.paint(inkAccent, "Arrow · первый запуск"), "")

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
		return workspaceBody{left: col}, []workspaceHint{{key: "Enter", label: "дальше", main: true}, {key: "Esc", label: "пропустить"}}
	}
	col.add("", v.paint(inkTitle, "Подключить Telegram?"))
	col.add(v.paintAll(inkMuted, flowText("Мастеру можно будет писать с телефона. Без него Arrow тоже работает, подключить можно позже в Настройках.", v.width))...)
	return workspaceBody{left: col}, []workspaceHint{{key: "Enter", label: "подключить", main: true}, {key: "Esc", label: "позже"}}
}
