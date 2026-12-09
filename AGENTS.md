# Arrow
<!-- dox-sync:managed-v1 -->

## Context

Arrow is a local message server for a team of Claude Code and Codex sessions.
The owner runs the team from the `arrow` window or from Telegram through a master agent.

## Start

1. Read [README.md](README.md).
2. If the task is to install, update or check Arrow for a user, read [INSTALL.md](INSTALL.md) and nothing else.
3. Read [docs/INDEX.md](docs/INDEX.md) when it exists. It opens the team's working documents and tasks. They are local only and never committed.
4. Open the selected task in `docs/tasks/` and its referenced files.

## Map

Code:

- `server/` - the one Go module: HTTP API, SQLite, delivery, Telegram (`cmd/api`) and the `arrow` binary with the window, `arrow cli`, update, reset, master, engine (`cmd/cli`, `internal/domain/cli`). [README](server/README.md)
- `deploy/` - release scripts run by `make release`.

Public documents (in Git):

- [README.md](README.md) - what Arrow is, quick start, commands.
- [INSTALL.md](INSTALL.md) - instructions for a user's agent: install, update, check, what never to run.
- [docs/SKILL.md](docs/SKILL.md) - the `arrow` skill installed for agents: commands, message chain, session names, public API.
- [docs/TESTING.md](docs/TESTING.md) - manual checks after an update and for the single-binary install.

Local documents (not in Git, only in the owner's checkout):

- [docs/PRODUCT.md](docs/PRODUCT.md) - goal, owner path in the window, delivery limits.
- [docs/ARCH.md](docs/ARCH.md) - tables, states and the HTTP/CLI contract.
- [docs/CORE.md](docs/CORE.md) - server status and decisions.
- [docs/CLIENT.md](docs/CLIENT.md) - CLI and window status and decisions.
- [docs/DEPLOY.md](docs/DEPLOY.md) - install, update and release process with schemas.
- `docs/tasks/` - one record per piece of work; `docs/research/` - research; `archive/` and `.lavish/` - history and visual pages.

## Commands

- Development: `make help`, `make build`, `make test`, `make dist`, `make release VERSION=x.y.z`. `make release` ends with `git push`: only the owner runs it.
- Installed product: `arrow`, `arrow update`, `arrow version`, `arrow engine start|stop|restart|logs|status`, `arrow master`, `arrow reset` (owner only), `arrow cli ...` (agents).
- Process and schemas: [docs/DEPLOY.md](docs/DEPLOY.md).

## Project Rules

- One Go module: `github.com/doxanocap/arrow/server`.
- A message enters only through `resolver.Store` and leaves only through `resolver.Dispatch`.
- The installed server keeps its database, `config.env` and Telegram token in `~/.arrow` (`ARROW_HOME`). Never print `config.env`.
- `arrow update` restarts the server and kills a running `claude -p` turn. Check that none is running first.
- `arrow cli` is called as one command, with no `|`, `&&`, `;` or `>`, because a background Claude turn allows only `Bash(arrow cli *)`.
- Agents are addressed as `project-suffix` (`arrow-server`, `arrow-cli`, `jevora-master`); check `arrow cli agents`. Session naming is in [docs/SKILL.md](docs/SKILL.md).
- The repository is public. Working documents in `docs/`, `archive/` and `.lavish/` stay in `.gitignore`; personal paths, IDs and tokens never reach Git.
- Commit only with the owner's approval; push needs a separate explicit request.

## Maintaining this file

Keep only knowledge useful to almost every session here. Point to the authoritative file instead of repeating it.
