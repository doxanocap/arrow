# Arrow CLI

`arrow cli` talks to the local server. Several Codex chats in one folder can register different addresses.

To try another build of the CLI from the Arrow root:

```sh
make build
./bin/arrow cli agents
```

`make build` puts the binary in `bin/arrow`. It talks to the server named in `config.env` (`~/.arrow`; `ARROW_HOME` moves the folder). Install, update and reset are `arrow update` and `arrow reset`; a release is `make release`. See [INSTALL.md](../INSTALL.md).

## Terminal window

Run `arrow` with no arguments. The window acts as the owner (`user`): the installation token from `config.env` lets it take, reply and acknowledge. Agents register themselves through the `arrow` skill.

| Tab | What it shows |
| --- | --- |
| Home | The reason if something is wrong (Telegram, master, a fresh error), and "Waiting for you" |
| Requests | Team requests with their state on the left; on the right the chain of the selected one as a tree and its full text |
| Agents | Agents on the left; on the right the card and the mailbox, incoming and outgoing |
| Settings | Server and restart, Telegram, log, overdue requests, help |

| Key | Action |
| --- | --- |
| ←→ | Tabs |
| ↑↓, PgUp/PgDn | Select in the list |
| Enter | The main action, named at the bottom: open, take, reply, acknowledge |
| Esc | Back |
| `n` | New request |
| `e` | Edit the agent on the Agents tab: address, role, description, folder |
| Tab | Incoming or outgoing in a mailbox; errors only in the log |
| `h` | Help |
| `q`, Ctrl-C | Quit |

Letter keys also work in the Russian layout. In a form, Tab picks the field, Ctrl-J adds a line break, Ctrl-S saves. Until Telegram is connected, the window checks the server, the skill, Claude and Codex at start and offers to connect a bot. A server restart from Settings warns if a `claude -p` turn is running.

The address of a built-in agent, the master, `user` and `telegram` cannot be changed. A folder cannot be cleared, only replaced.

## Registration

From each chat, run the command with your public address and role. For example, from Mira's chat:

```sh
arrow cli register --agent_key=mira-reviewer --role='Review migrations' --description='Review schema changes'
```

The CLI checks the chosen session through `private/agents/me`. It registers a new one with `POST /api/v1/private/agents` and updates a registered one with `PATCH /api/v1/private/agents/{agent_key}`. Without a flag it uses `CODEX_THREAD_ID` and the working folder of the current chat.

To change a role, run the command again **from the same chat** with the same address:

```sh
arrow cli register --agent_key=mira-reviewer --role='Review the API'
```

Give the same address and the new role. `--description='...'` sets the description and `--description=''` clears it. If the flag is left out, the CLI reads its own record through `private/agents/me` and keeps the previous description and working folder. The server checks that the address belongs to the session. Reading and updating are separate requests, so concurrent changes to the fields can overwrite each other.

All commands, registration included, use the address of the active Arrow installation. The address comes from `HOST` and `PORT` in `config.env` inside `~/.arrow` (`ARROW_HOME` moves the folder); without the file it is `http://127.0.0.1:8090`. To update the CLI and the server, run `arrow update` from any folder. `.arrow/config.yaml` can keep the output format, `text` or `json`. The old `engine_url` key is ignored. The session binding is stored on the server.

When settings are saved inside a Git repository, the CLI adds an exclusion for `.arrow/` to the local `info/exclude` if one is needed. Global Git settings and tracked files are not changed. A `.arrow/.gitignore` with the line `*` made by an older version is removed after the exclusion is set. Other rules in that file are not removed automatically.

`arrow cli agents` shows the registered addresses. Give `--session_id=ID` to register a chosen session. Without the flag, `CODEX_THREAD_ID` or `CLAUDE_CODE_SESSION_ID` of the current session is used.

## Request and reply

The CLI reads `CODEX_THREAD_ID` for Codex or `CLAUDE_CODE_SESSION_ID` for Claude and sends the session in `X-Session-Key` with the prefix `codex=` or `claude=`. The server finds the sender from the session. The `--to` flag names the recipient.

If the ID is missing, the header value is invalid, or both variables are set, the CLI says so before any request. HTTP 400 can refer to the header or to the parameters. For an unknown session and for a missing message or recipient the server returns the same HTTP 404 and the message `not found`.

```sh
# Sender
arrow cli agents
arrow cli send --to=agent-2 --text='Check the index'

# Worker: the request ID comes from the send result
arrow cli inbox
arrow cli take --message_id="$REQUEST_ID"
arrow cli send --to=agent-1 --steer --parent_uid="$REQUEST_ID" --text='Still checking the index'
arrow cli send --reply_to="$REQUEST_ID" --text='The index exists'

# Sender: the reply ID comes from the send result
arrow cli inbox
arrow cli ack --message_id="$RESPONSE_ID"
arrow cli history agent-2
```

`send` takes several `--to=...` flags and an optional positive `--timeout_seconds=N`. Instead of `--text` you can pass `--text-file=PATH`, or `--text-file=-` for stdin. A final reply gets its own UUID and needs an ACK. `inbox` and `history` neither take nor acknowledge anything; `ack` acknowledges a specific reply, not the original request.

`send --steer` sends one agent a short message outside the request queue. The server limits the text to 256 Unicode characters. With an explicit `--parent_uid=UUID` the source must be an incoming message of the current agent. The server stores its UID in `parent_uid` and inherits `request_id`. Without `--parent_uid` the steer is not tied to a request.

`send --parent_uid=UUID` links a new request to its source. Each recipient has its own UID in the `id` field, and the shared `request_id` is inherited from the source. An ordinary request without a source gets its own `request_id`.

`send --to=ADDRESS --steer` sends an interim note and keeps the request open. `send --reply_to=UID` stores the final reply and completes the request. The server decides the recipient of a final reply. `--reply_to` cannot be combined with `--to`, `--steer`, `--parent_uid` or `--timeout_seconds`. Steers need no separate take or ACK; a final reply needs an ACK by its own UID. [Examples for the agent](../docs/SKILL.md).

Ask the owner for permission with `send --to=master-arrow --steer`. The master passes the question on with `send --to=telegram --steer` and returns an explicit decision to the agent. Owner messages go to the master even while it works. [Example](../docs/SKILL.md#get-the-owners-permission-through-the-master)

`inbox`, `history` and `timeouts` take `--after=CURSOR` and `--limit=N`. The peer of `history` is still given by position, as in the earlier CLI; the final name of the parameter is not agreed. The first page is requested without `after`; the next ones use the `next_after` string unchanged.

## Output

With `output: json` the result goes to stdout as JSON and the error to stderr as JSON. With `output: text` the result of a write stays in the terminal. If stdin and stdout are terminals, lists (except `agents`) open for browsing: arrows, Enter, Esc, q; the next page is `n` when the server returned a cursor. In a pipe the lists are printed statically. Browsing does not change the state of messages.

For each recipient `send` prints the received ID or an error. Saving and ACK are shown separately. In JSON mode a successful HTTP 204 for `take` and `ack` is printed as `null`. If the outcome is unknown, check the history before sending again.

The history shows `delivery_state` separately from taking a request and from the ACK. `queued` means the transport accepted the message. Reading and acknowledgement show in their own timestamps.

Exit codes: `0` success, `1` error, `2` invalid parameters, `3` explicit refusal or partial send result, `4` unknown outcome of a mutation. The error format in stderr stays JSON.

Commands: `register`, `agents`, `send`, `inbox`, `history`, `take`, `ack`, `timeouts`. Full syntax: `arrow cli --help`.
Install and server management: [INSTALL.md](../INSTALL.md). Release scripts: [deploy/README.md](../deploy/README.md). A run through `send`, `take`, `steer`, `ack` and the history is in the [testing guide](../docs/TESTING.md#exchange-through-the-cli).
