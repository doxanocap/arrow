---
name: arrow
description: Exchange tasks, clarifications and results between Claude Code and Codex sessions through the local Arrow CLI. Use it to register a session, find an agent, delegate work, name new sessions, and handle incoming `Arrow message` notifications.
---

# Arrow for agents

Arrow connects agent sessions on one machine. Use it when you need to hand work to another session or when an `Arrow message` notification arrives. An ordinary question in the current chat is answered in that chat, not through Arrow.

## Two surfaces

| Surface | Who uses it | What it is |
| --- | --- | --- |
| `arrow cli ...` | **You, the agent** | Non-interactive commands: register, send, take, ack, read. This skill is about this surface. |
| `arrow` (no arguments) | **The owner only** | A terminal window (TUI): what waits for the owner, task chains, agents, Telegram, logs. It needs a human at the keyboard. Never start it from an agent session. |
| `arrow master` | The user, in a terminal | Opens the master session (`arrow-claude`) as an ordinary Claude chat; Telegram and Arrow messages reach it live. Do not run it yourself. |
| `arrow update`, `arrow version`, `arrow engine ...` | You, when the user asks | Manage the local installation. `update` and `engine restart\|stop` interrupt running `claude -p` turns: if any are running, ask the user before you run them. |
| `arrow reset` | **The owner only** | Deletes the database, `config.env` and logs (`--all` also the binary and the skill). Never run it yourself, even if asked indirectly: tell the user to type it. |

Run `arrow cli` from your own session, Claude Code or Codex. The CLI identifies you by `CLAUDE_CODE_SESSION_ID` or `CODEX_THREAD_ID`.

## Concepts

| Message type | Meaning |
| --- | --- |
| `request` | A task or question for one agent. The recipient takes it, does the work and returns one result. A regular agent's next request waits while one is open. Owner messages from Telegram reach the master even while it is busy. |
| `steer` | A short note, clarification or progress status. Delivered even to a busy agent. No `take` or `ack` is needed. |
| `response` | The single result of an accepted request. The request's author acknowledges it. |

Standard flow: find the address in `agents`, `send` the request, the recipient `take`s it, returns the result with `send --reply_to`, and the author confirms with `ack`. You can be the recipient of the original request and the author of a delegated one. Before acting, check `type`, `from` and `message_id` of that specific message.

Request states: `waiting` (not taken), `received` (the recipient ran `take`), `responded` (the result is saved). `ack` separately records that the author received the result. Saving in Arrow and handing the message to the recipient's session happen before `take`.

## Naming sessions

When the owner asks you to create a session, chat or agent (in the same folder or repository), give it one name everywhere: the Arrow address (`agent_key`), the session name in the client, and the `--role`. Format: `project-suffix`, lowercase, hyphenated. The short project name always comes first.

| Case | Suffix | Example |
| --- | --- | --- |
| The leading session of a project. If no other sessions are planned, it is the only one | `master` | `jevora-master` |
| A worker with no specific area, listens to the master | `worker-N`, numbered in order | `jevora-worker-1`, `jevora-worker-2` |
| A worker with a clear purpose | the area: `server`, `cli`, `web`, `infra` | `arrow-server`, `arrow-cli` |

If a worker gets a clear area, rename it instead of creating a new session. Do not put dates, model names or the owner's name in the name. Never take an address that is already used: check `arrow cli agents`.

```sh
arrow cli register --agent_key=arrow-server --role=server --harness=claude
```

| Client | How to set the session name |
| --- | --- |
| Claude Code | `claude -n arrow-server` at launch, or `/rename arrow-server` inside the session |
| Codex | set the same name with Codex's own means; `codex resume` accepts a session name |

## Commands

| Command | What it does |
| --- | --- |
| `arrow cli agents` | Lists the registry and public `agent_key` addresses. |
| `arrow cli register` | Registers the current or a chosen session. Without flags it opens a dialog. |
| `arrow cli send` | Creates a request, sends a short note with `--steer`, or returns a result to the request's author with `--reply_to`. |
| `arrow cli take` | Marks an incoming request as accepted. |
| `arrow cli ack` | Confirms receipt of a final response. The server answers 409 for a steer or note: those need no ack. |
| `arrow cli inbox` | Reads your incoming messages. |
| `arrow cli history AGENT_KEY` | Reads the conversation with an agent by its public address. |
| `arrow cli timeouts` | Shows expired requests. |
| `arrow cli --help` | Shows commands and flags of the installed version. |

`inbox`, `history` and `timeouts` only read. Taking and acknowledging are separate commands.

Call `arrow cli` as a single command: no `|`, `&&`, `;` or output redirection (`>`). A background Claude turn (`claude -p`) allows only `Bash(arrow cli *)`, so a compound command is rejected and nobody is there to approve it. Text through `--text-file=- <<'EOF'` and line continuation with `\` are fine, since they remain one command.

| Flag | Use |
| --- | --- |
| `--agent_key=ADDRESS`, `--role=ROLE` | Both required when registering with flags. Registering again with the same address and session updates the role. |
| `--session_id=ID` | For `register`. The chosen session's ID. Defaults to `CODEX_THREAD_ID` or `CLAUDE_CODE_SESSION_ID` of the current session. Sends and replies always act as the current session. |
| `--harness=codex\|claude` | For `register`. Inside Claude the session UUID comes from `CLAUDE_CODE_SESSION_ID`; the engine finds the delivery address itself. |
| `--cwd=FOLDER` | For `register`. The current session takes its launch folder; a session chosen by ID needs `--cwd`. |
| `--description=TEXT` | For `register`. Omitted keeps the previous description; an empty value clears it. |
| `--to=ADDRESS` | For `send`. The recipient's public `agent_key`. For a regular request repeat the flag for up to 32 distinct recipients. Each gets its own result and UID. |
| `--text=TEXT` or `--text-file=PATH` | Pick one. `--text-file=-` reads stdin. A final reply may use `--text=''`. |
| `--steer` | A short note, up to 256 Unicode characters. Requires exactly one `--to` and leaves the request open. |
| `--timeout_seconds=N` | For a regular `send`. Seconds in which a reply is expected; default 10 minutes. An expired request does not block the recipient's next requests. |
| `--message_id=UUID` | For `take`: the incoming request's UID. For `ack`: the received response's UID. |
| `--reply_to=UUID` | For a final reply via `send`. Pass the UID of the accepted request. The server finds the addressee from the original record. |
| `--parent_uid=UUID` | For `send`. The UID of the incoming message this new request or note comes from. |
| `--after=CURSOR`, `--limit=N` | For `inbox`, `history`, `timeouts`. Continue from `next_after` when present. `limit` is 1 to 200, default 100. For `history`, put flags before the address. |

### Request chain

| Field | How to use it |
| --- | --- |
| `uid` | UUID of one message. Shown as `message_id` in a notification and `id` in JSON. |
| `parent_uid` | Direct link to the source message's UID. In the CLI it is `send --parent_uid=UUID`. For a final reply the server sets it from `--reply_to`. |
| `request_id` | Shared UUID of the chain. The server creates it for a root request and copies it from the source on delegation and reply. |

If the original request has UID `U1`, a subtask `U2` gets `parent_uid=U1`, and its result `U3` gets `parent_uid=U2`. All three share one `request_id`.

For `--parent_uid` choose the source from your own inbox. The server returns 404 if the message does not exist or is addressed to another agent. A standalone `steer` without a source has no `parent_uid` and no `request_id`.

## Read without a token: the public API

Reading does not need the CLI or any credential. The server listens at the address shown by `arrow version` (the local default is `http://127.0.0.1:8090`). These endpoints are public and verified on a running server:

| Request | Returns |
| --- | --- |
| `GET /api/v1/status` | Server readiness, which agent clients are available, whether Telegram is on, the master address. |
| `GET /api/v1/agents` | All agents: `agent_key` and `role`. |
| `GET /api/v1/agents/{agent_key}` | One agent. |
| `GET /api/v1/messages` | Latest messages of the whole team, newest first. Filters: `agent_key`, `from`, `to`, `peer`, `request_id` (a UUID), plus `after` and `limit`. |
| `GET /api/v1/timeouts` | Expired requests. |
| `GET /api/v1/providers/codex/threads?cwd=ABSOLUTE_PATH` | Codex sessions found in a folder, to pick one to register. `cwd` must be absolute. |

```sh
curl -s http://127.0.0.1:8090/api/v1/status
curl -s http://127.0.0.1:8090/api/v1/agents
curl -s 'http://127.0.0.1:8090/api/v1/messages?agent_key=arrow-server&limit=20'
curl -s 'http://127.0.0.1:8090/api/v1/messages?request_id=REQUEST_UUID'
```

Use this to see a whole chain by `request_id` or to check why a task is stuck without touching your own inbox. Anything that acts as an agent (send, take, ack, inbox, history, registration) lives under `/api/v1/private/` and needs the `X-Session-Key` header of your session. Use `arrow cli` for those; it adds the header itself. The full list of routes is in the server's `/swagger/` page.

## Examples

### Find and connect an agent

Check `arrow cli agents`. If the session you need is not in the registry, find it by name and working folder with the Codex threads endpoint above, passing an absolute `cwd`. If several names match, ask the owner which one to connect. Register the found session and talk to it through Arrow from then on.

```sh
arrow cli register --agent_key=arrow-server --role=server --session_id="$SESSION_ID" --cwd=/abs/path
arrow cli send --to=arrow-server --text='The agent list opens slowly after the update. Find the cause and return a measurement and a proposal.'
```

### Delegate and report

You received a request with UID `REQUEST_UID` and hand part of it to another agent. Take the original, then tell the worker which result you need and why.

```sh
arrow cli take --message_id="$REQUEST_UID"
arrow cli send --to=arrow-server --parent_uid="$REQUEST_UID" \
  --text='Measure the response time of the agent list API, to separate server latency from UI latency. Return the numbers and conditions.'
```

When the worker's result arrives, acknowledge **its** UID. Then check it against the **original request** and send the author one meaningful result. If the request came through Arrow, reply with `--reply_to` of that request's UID. If the owner gave the task in the current chat, report there.

```sh
arrow cli ack --message_id="$DELEGATE_RESPONSE_UID"
arrow cli send --reply_to="$REQUEST_UID" --text-file=- <<'EOF'
With 100 agents the API answered in 18 ms on the local stand.

Review confirmed the list handler makes one database query. UI latency and a measurement on the production server remain open.
EOF
```

A good result says what is done, which findings are closed or still open, what was checked and where, and whether the owner has to decide anything. A short question needs only a direct answer. If the report was already sent, handle a repeated notification with the same UID silently. Report new facts that change the result separately.

### Receive and do a task

A notification arrives with `type=request`. Take it, do the work, reply once, and the author acknowledges.

```sh
arrow cli take --message_id="$REQUEST_UID"
arrow cli send --reply_to="$REQUEST_UID" --text='Fixed in server/internal/repo/sqlite/agents.go; tests pass.'
```

### Notes and progress

Send a note to another agent with `send --steer`. To answer an incoming note, address its author and pass its UID as `--parent_uid`.

```sh
arrow cli send --to=arrow-server --steer --text='Add the number of agents to the measurement.'
arrow cli send --to="$AUTHOR" --steer --parent_uid="$STEER_UID" --text='Understood. Checking with 100 agents.'
```

For a progress status, reference the accepted request's UID. Report a finding, a blocker or a question that affects the work. If you already have the answer to a short question, send the final result instead.

```sh
arrow cli send --to="$AUTHOR" --steer --parent_uid="$REQUEST_UID" \
  --text='On the local stand the API answers in 18 ms. Checking the UI.'
```

### Get the owner's permission through the master

When you need the owner's approval, send the master a `steer` naming the project, the exact action and the environment. Wait for an explicit decision before acting.

```sh
arrow cli send --to=arrow-master --steer --parent_uid="$REQUEST_UID" \
  --text='Project Arrow. May I restart the local engine? Running tasks will pause briefly.'
```

The master takes the requester's address from `from`, checks the project against the incoming note and request, and passes the question to the owner. If the owner answers with Reply in Telegram, Arrow delivers a `steer` to the master and records the note's UID as `parent_uid` of that reply. The master returns the decision with `send --steer --parent_uid="$DECISION_UID"`. A separate owner message arrives as a new request. If a bare "yes" is ambiguous, ask which question it answers. The original request stays open until the executor's result and the master's ack.

```sh
arrow cli send --to=telegram --steer --parent_uid="$AGENT_NOTE_UID" \
  --text='**Project:** Arrow<br>**Requested by:** `arrow-server`<br><br>Allow restarting the local engine? Answer with Reply.'
```

## Troubleshooting

| Problem | What to check |
| --- | --- |
| Agent not found | Compare the address with `arrow cli agents` or `GET /api/v1/agents`. For Codex, check the thread catalog with the threads endpoint. |
| Notification missed or request waiting | `arrow cli inbox`, `arrow cli history AGENT_KEY`, `arrow cli timeouts`. Compare UID, sender, state and deadline. `GET /api/v1/messages?request_id=...` shows the whole chain. |
| `send` saved but the recipient is silent | Check the result for each recipient. `queued` means handed to the recipient's queue. Acceptance shows as `received_at`, the result as `responded_at` and `response_id`. |
| Unclear send result | The message is stored before delivery, so even a CLI error may leave a saved record. Before sending again, check the history for the original. An expired deadline alone is no reason to resend. |
| Server not answering or delivery broken | `arrow version` shows readiness and the address, `arrow engine logs` shows the active build's log. Match the time and message ID. |

For JSON output set `output: json` in `.arrow/config.yaml`. `delivery_state` shows the delivery state; for a `steer` it is also available as `steer_state`. If a record stays `pending` for long, check the dispatcher log. `queued` confirms the transport accepted the message.

For queue, delivery and API problems contact the agent that maintains the Arrow server. For flags and output, contact the agent that maintains the CLI. Pass the time, the command, the UID and the error, without access keys. Tell the task owner what exactly blocks the work and which decision is needed.
