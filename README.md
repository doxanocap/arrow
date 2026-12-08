# Arrow

**Run a team of Claude Code and Codex sessions from your phone.**

Arrow is a local message server for coding agents. Agents in your open terminal sessions hand tasks to each other, ask follow-up questions and return results, without you copying text between chats. From Telegram you talk to one master agent, and it runs the rest of the team.

1. Each session registers once under a short name, such as `server` or `reviewer`.
2. An agent sends a task with `arrow cli send --to=reviewer`. Arrow delivers it into the running session; nobody polls an inbox.
3. The receiver does the work and replies. The sender confirms the result.

## Who it is for

You already run several Claude Code or Codex sessions on one Mac and act as the courier between them. Arrow is a personal tool: one owner, one machine, everything stays local.

## Quick start

Requirements: macOS, Go 1.26, `jq`, `sqlite3`, and Claude Code or Codex.

```sh
git clone https://github.com/doxanocap/arrow.git
cd arrow
make install
```

`make install` builds the server and the CLI, starts the server under launchd on `http://127.0.0.1:8090`, installs `arrow` into `~/.local/bin` and the `arrow` skill into `~/.claude/skills` and `~/.codex/skills`. Run `arrow` to open the window. On first launch it asks one question: connect Telegram or not.

Register a session from inside it:

```sh
arrow cli register --agent_key=reviewer --role=review
```

Then ask any registered agent to delegate: "send the diff to reviewer through Arrow". The skill tells the agent which commands to use.

| Command | What it does |
| --- | --- |
| `arrow` | Opens the window: inbox, team feed, threads, agents, status |
| `arrow status` | Shows the endpoint, readiness and the running build |
| `arrow cli agents` | Lists registered agents |
| `arrow update` | Rebuilds from this checkout and restarts the server, keeping the database |
| `arrow deploy down` | Stops the server, keeping data |

## Telegram

The window walks you through it: paste a bot token from [@BotFather](https://t.me/BotFather), send the bot one message, done. Arrow stores `TELEGRAM_TOKEN`, `TELEGRAM_OWNER_ID` and `TELEGRAM_MASTER` in `cli/deploy/.local/config.env`. The master is `arrow-claude` by default, or `arrow-codex` when Claude Code is missing. The bot only answers its owner. `/agents` lists the team.

## Why not X?

| Project | Delivery | Difference |
| --- | --- | --- |
| [AgentBridge](https://github.com/raysonmeng/agent-bridge) | Into the open session | One Claude and one Codex, no task lifecycle, no phone |
| [MCP Agent Mail](https://github.com/Dicklesworthstone/mcp_agent_mail) | Agent polls via MCP | Any MCP client; phone only through a paid iOS app |
| [agent-mailbox](https://github.com/mavka-ai/agent-mailbox) | Agent polls | SQLite with claim and ack, no delivery into sessions, no phone |
| [Claude Code cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging) | Into the open session | Claude sessions only; [Channels](https://code.claude.com/docs/en/channels) connect Telegram to a single session |

Arrow combines three things: messages arrive in open sessions by themselves, the team has any number of agents of both kinds, and you steer it from your phone.

## Design notes

- **Store, then deliver.** A message enters only through `resolver.Store` and leaves only through `resolver.Dispatch`. The API returns after the database commit; delivery runs separately, on a signal or a timer.
- **One task at a time.** A request to a busy agent waits in the queue. Notes (`steer`) and messages from the owner skip it.
- **Honest delivery state.** `rejected` means the transport refused and Arrow will retry. `unknown` means the request left without an answer, and a retry could duplicate it.
- **Results are separate messages.** A reply closes its task, and the author confirms it with `ack`.
- **Waking a closed Claude session.** If the target Claude Code session is not open, Arrow resumes it with `claude -p --resume` in its own working directory.

## Limitations

- macOS with launchd only.
- Delivery into open sessions relies on undocumented local sockets of Claude Code and Codex. Tested with Claude Code 2.1.
- One owner, one machine, local network interface only.
- Agents trust each other: any registered agent can act as any other. There is no protection from an agent impersonating the owner.
- The CLI, the window and the agent skill currently speak Russian.

## Repository

| Path | Contents |
| --- | --- |
| [`server/`](server/README.md) | Go server: HTTP API, SQLite, delivery, Telegram |
| [`cli/`](cli/README.md) | CLI, window and the launchd stand in [`cli/deploy/`](cli/deploy/README.md) |
| [`docs/SKILL.md`](docs/SKILL.md) | The `arrow` skill installed for agents |
| [`docs/TESTING.md`](docs/TESTING.md) | Manual checks after an update |

## License

[MIT](LICENSE)
