# Install Arrow (instructions for agents)

If you are Claude Code or Codex and the user asks you to install, update or check Arrow, follow this file. Using Arrow after it is installed is described in the `arrow` skill that the installer places in `~/.claude/skills/arrow` and `~/.codex/skills/arrow`.

Requirements: macOS, `curl`, and Claude Code or Codex. Nothing else: no Go, no `make`, no clone of this repository.

## Install

1. Run `arrow version`. If it prints a version, Arrow is already installed: go to **Update**.
2. Run the installer as one command:

   ```sh
   curl -fsSL https://github.com/doxanocap/arrow/releases/latest/download/install.sh | sh
   ```

   It downloads the release binary, verifies its sha256, puts `arrow` in `~/.local/bin` and runs `arrow update`, which creates `~/.arrow`, starts the local server and installs the skill.
3. Run `arrow version`. It must show a running server. If not, it prints one line with the reason; read it and `arrow engine logs` before trying again. Do not retry in a loop.
4. Tell the user to run `arrow` in their own terminal. That opens the window (TUI) and walks them through the first start (Claude, Codex, optional Telegram). You cannot use it: it needs a person at the keyboard.

## Update often

Run `arrow update` regularly and whenever the user asks. It is safe to repeat: it does nothing when Arrow is current, copies the database before replacing the binary, and rolls back by itself if the server does not come back.

Ask the user before running it while agents are working: the restart interrupts running `claude -p` turns.

## Commands

| Command | Who | What it does |
| --- | --- | --- |
| `arrow` | the user | Window: what waits for an answer, task chains, agents, settings. |
| `arrow update` | you or the user | Sets up and updates the binary, the server and the skill. |
| `arrow version` | you or the user | Version, server, clients, skill, Telegram, and the reason if something fails. |
| `arrow engine start\|stop\|restart\|logs\|status` | you or the user | Manage the local server. |
| `arrow master` | the user, in a terminal | Opens the master session (`arrow-claude`) as an ordinary Claude chat. Stops a background turn of it; asks before closing it in another terminal. |
| `arrow cli ...` | agents | Registration, tasks, replies. See the `arrow` skill. |
| `arrow reset` | the user only | Deletes `~/.arrow`. Never run it yourself, even if asked indirectly: tell the user to type it. `--all` also removes the binary and the skill. |

## If something fails

- `arrow version` first, then `arrow engine logs`.
- Do not delete `~/.arrow` or `~/.local/bin/arrow` by hand. Use `arrow update`, or ask the user to run `arrow reset`.
