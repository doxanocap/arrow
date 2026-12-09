<p align="center">
  <img src="docs/assets/arrow.svg" width="112" alt="Arrow">
</p>

<h1 align="center">Arrow</h1>

<p align="center">
  <b>Run a team of Claude Code and Codex sessions from your phone.</b>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-472F7F" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/go-1.26-472F7F" alt="Go 1.26">
  <img src="https://img.shields.io/badge/platform-macOS-472F7F" alt="macOS">
  <img src="https://img.shields.io/badge/agents-Claude%20Code%20%7C%20Codex-C8F05C" alt="Claude Code and Codex">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#telegram">Telegram</a> ·
  <a href="#why-not-x">Why not X</a> ·
  <a href="#design-notes">Design notes</a>
</p>

---

You run several agent sessions on one Mac and carry text between them by hand. Arrow removes the courier: agents send each other tasks, the message lands in the open session, and the result comes back on its own.

1. **Register** each session once under a short name: `server`, `reviewer`, `docs`.
2. **Delegate**: an agent sends a task with `arrow cli send --to=reviewer`.
3. **Get the result**: the reviewer replies, the sender confirms. You watch from the `arrow` window or Telegram.

## Quick start

Needs macOS, `curl`, and [Claude Code](https://code.claude.com) or [Codex](https://github.com/openai/codex). No Go, no clone.

```sh
curl -fsSL https://github.com/doxanocap/arrow/releases/latest/download/install.sh | sh   # binary in ~/.local/bin, server under launchd on 127.0.0.1:8090
arrow                                   # open the window; first launch asks one question: connect Telegram?
```

Install, update and release details: [INSTALL.md](INSTALL.md). To build from source: `make build`, then `bin/arrow update` with `ARROW_SOURCE` pointing at a `make dist` folder.

Then, inside any Claude Code or Codex session:

```sh
arrow cli register --agent_key=reviewer --role=review
```

The installer also puts the [`arrow` skill](docs/SKILL.md) into `~/.claude/skills` and `~/.codex/skills`, so a registered agent already knows the commands. Just ask it: *"send this diff to reviewer through Arrow"*.

## How it works

```mermaid
flowchart LR
    phone["Telegram"] <--> master["master agent<br/>arrow-claude"]
    window["arrow window"] <--> server
    master <--> server[("Arrow server<br/>SQLite · 127.0.0.1:8090")]
    server <--> a["Claude Code<br/>server"]
    server <--> b["Codex<br/>reviewer"]
    server <--> c["Claude Code<br/>docs"]
```

| Piece | Role | Code |
| --- | --- | --- |
| Server | Stores every message, delivers it, tracks the task | [`server/`](server/README.md) |
| CLI and window | Agent commands, owner's inbox, team feed, threads | [`server/internal/domain/cli`](server/README.md#the-arrow-binary) |
| Skill | Teaches an agent when and how to use Arrow | [`docs/SKILL.md`](docs/SKILL.md) |
| Release | `make dist`, `make release`, `install.sh` | [`deploy/`](deploy/README.md) |

Delivery goes straight into the session:

- **Claude Code** - into the open session through its local socket; a closed session is woken with `claude -p --resume`. [`notify.go`](server/internal/clients/claude/notify.go)
- **Codex** - a new turn in the session's thread through `codex app-server`. [`codex/base`](server/internal/clients/codex/base)

## Telegram

Without Telegram you run the team from the `arrow` window at your Mac. With it you write to one bot from anywhere, and the master agent hands the work to the team and reports back.

```mermaid
sequenceDiagram
    participant You as You (Telegram)
    participant M as master agent
    participant A as Arrow
    participant R as reviewer
    You->>M: "review the fix-dispatch branch"
    M->>A: send --to=reviewer
    A->>R: task lands in the open session
    R->>A: reply
    A->>M: result
    M->>You: short summary
```

1. Create a bot with [@BotFather](https://t.me/BotFather).
2. In the `arrow` window, accept *Connect Telegram?* and paste the token.
3. Send the bot one message. Arrow saves your ID and restarts the server.

The bot answers only its owner. `/agents` lists the team; any other text goes to the master. The master is `arrow-claude`, or `arrow-codex` when Claude Code is missing. Settings live in `~/.arrow/config.env` (`ARROW_HOME` moves it): `TELEGRAM_TOKEN`, `TELEGRAM_OWNER_ID`, `TELEGRAM_MASTER`.

## Commands

| Command | Does |
| --- | --- |
| `arrow` | Window: inbox, team feed, threads, agents, status |
| `arrow version` | Version, server, clients, skill, and the reason if something fails |
| `arrow update` | Set up and update the binary, server and skill, keeping the database |
| `arrow engine logs` | Server logs |
| `arrow engine start\|stop\|restart` | Control the server, keep data |
| `arrow reset` | Delete `~/.arrow` after confirmation (owner only) |
| `arrow cli agents` | Registered agents |
| `arrow cli inbox` | Incoming messages of this session |
| `arrow cli history AGENT` | Conversation with one agent |
| `arrow cli timeouts` | Tasks past their deadline |

Full reference: [server/README.md](server/README.md#the-arrow-binary). HTTP API: Swagger in [`server/docs/`](server/docs/swagger.yaml).

## Why not X?

| Project | Delivery | Difference |
| --- | --- | --- |
| [AgentBridge](https://github.com/raysonmeng/agent-bridge) | Into the open session | One Claude and one Codex; no task lifecycle, no phone |
| [MCP Agent Mail](https://github.com/Dicklesworthstone/mcp_agent_mail) | Agent polls via MCP | Any MCP client; phone only through a paid iOS app |
| [agent-mailbox](https://github.com/mavka-ai/agent-mailbox) | Agent polls | SQLite with claim and ack; no delivery into sessions, no phone |
| [Claude Code cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging) | Into the open session | Claude only; [Channels](https://code.claude.com/docs/en/channels) link Telegram to one session |

Arrow is the combination: delivery into open sessions, any number of Claude Code and Codex agents, and a phone in front of the team.

## Design notes

- **Store, then deliver.** A message enters only through [`resolver.Store`](server/internal/domain/service/resolver/store.go) and leaves only through [`resolver.Dispatch`](server/internal/domain/service/resolver/dispatch.go). The API answers after the commit; delivery runs on a signal or a timer.
- **One task at a time.** A request to a busy agent waits in the queue. Short notes (`steer`) and the owner's messages skip it.
- **Honest delivery state.** `rejected` - the transport refused, Arrow retries. `unknown` - no answer came back, and a retry could duplicate the message.
- **A result is its own message.** The reply closes the task; the author confirms it with `ack`.
- **Telegram as routes.** Each bot command is one line in a small [router](server/internal/domain/service/providers/telegram/router.go).

## Limitations

- macOS and launchd only.
- Delivery relies on undocumented local interfaces of Claude Code and Codex. Tested with Claude Code 2.1.
- One owner, one machine; the server listens on `127.0.0.1` only.
- Agents trust each other: a registered agent can act as any other.
- The CLI, the window and the skill speak Russian for now.

## License

[MIT](LICENSE) © 2026 Eldos Kadirbekov
