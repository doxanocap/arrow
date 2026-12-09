# Testing Arrow

## What was confirmed by 26 November

The working history holds three separate pieces of evidence:

- An agent got permission for one `arrow version`, returned the result, and the master set the ACK. The first approval came as a separate request.
- In another approval, the owner's Reply arrived as a `steer` with the `parent_uid` of the original note.
- Telegram accepted the corrected text with explicit paragraphs. How the last reply looks on a phone, and the refusal branch, are still to be checked separately.


## After installing

Run `arrow update`, then check the installed CLI and server.

```sh
arrow version --json | jq '{version, ready: .server.ready, address: .server.address}'
arrow cli --help
arrow cli agents
curl -fsS http://127.0.0.1:8090/swagger/doc.json |
  jq -e '.paths | has("/api/v1/private/messages/send")'
```

Expect `ready: true`, the expected version, the `send --reply_to` command in the help, and the new send route in Swagger. For an install on another port, take the address from `arrow version`.

After a reset, check the initial schema through SQLite in read-only mode.

```sh
sqlite3 -readonly ~/.arrow/data/arrow.db '
  SELECT version_id FROM goose_db_version WHERE is_applied = 1 ORDER BY version_id;
  SELECT name FROM agents ORDER BY id;
  SELECT next_offset FROM telegram WHERE id = 0;
'
```

On a fresh database Goose shows the service version `0` and migration `1`. The registry has `user`, `telegram` and `master-arrow`. The cursor is `0` until the first Telegram update is processed.

## Exchange through the CLI

For live checks use two dedicated Codex chats. The example with the addresses `qa-a` and `qa-b` creates registrations and a conversation. There is no API to delete test records. Pick a disposable database if these records must not stay after the run.

| Where | Command | What to check |
| --- | --- | --- |
| From chat A | `arrow cli register --agent_key=qa-a --role=qa` | The address appeared in `arrow cli agents`. |
| From chat B | `arrow cli register --agent_key=qa-b --role=qa` | B got its own address. Registering B again with a new role keeps its data and history. |
| A | `arrow cli send --to=qa-b --text='Arrow check'` | The command returned the request UID. B got a `request` notification with the same UID. |
| B | `arrow cli inbox`, then `arrow cli take --message_id="$REQUEST_UID"` | `received_at` is set. `REQUEST_UID` comes from the first `send`. |
| A | `arrow cli send --to=qa-b --text='Second request'`, then `arrow cli send --to=qa-b --steer --text='Clarification'` | While the first request is open the second waits, and the clarification reaches B. |
| B | `arrow cli send --to=qa-a --steer --parent_uid="$REQUEST_UID" --text='Check in progress'` | The status reaches A. `parent_uid` points to the request, `request_id` matches, `responded_at` of the request is empty. |
| B | `arrow cli send --reply_to="$REQUEST_UID" --text='Done'` | The command returns the reply UID. The request gets `responded_at` and `response_id`. Repeating it returns exit code `3` and the reason for the refusal. |
| A | `arrow cli ack --message_id="$RESPONSE_UID"`, then `arrow cli history qa-b` | Use the reply UID. The history shows `ack_at`. The history survives a restart. |

To check an overdue request, add `--timeout_seconds=2` to a separate `send`. Before the worker replies, the record must appear in `arrow cli timeouts` after the deadline. For a partial send pass two `--to` values, one registered and one missing address. Expect the UID of the first message, `recipient_not_found` for the second recipient, and exit code `3`.

`queued` means the message was handed to the transport. That the request was taken shows in `received_at`, the result in `response_id`, and the acknowledgement of the result in `ack_at`.

## Telegram

Check in the private chat of the connected bot, as the owner.

1. Send `/agents`. The bot returns the registry and the Codex catalog. The command does not create a request for the master.
2. Send a request, then a second one while the master works. Both must appear in the master's inbox and reach Codex. Look at the records in `arrow cli`, with the `master-arrow` mailbox selected.
3. Check two long messages: a Telegram Reply and a separate `/steer` command without Reply. Each must be stored as a `steer` with the first 256 Unicode characters. For the command, the `/steer` prefix counts toward the limit. The next message must be processed.
4. Wait for the result of the first request. In Telegram check that it shows as a Reply to the original message. Open a reply with two separate thoughts. The title, the author and the start of the body must be told apart. Each thought starts in its own paragraph. After the signature, between paragraphs and next to a list or code block, at most one empty line is allowed. Check **bold**, *italic*, `code` and a list in one message. The API response and the line breaks in SQLite confirm that the text was sent and stored. Check the visible spacing in the Telegram app.

If something hangs, look at `arrow engine logs`. `telegram_poll` handles receiving and the cursor, `message_dispatch` reads the queue and calls the right transport. Telegram polling and sending from the queue work independently.

## Approving an action through Telegram

Check on a local Arrow with a connected Telegram bot and a dedicated `qa-approval` session. The owner answers from the bot's private chat. Before the run, note the address and version from `arrow version`, check `ready`, and check that both agents are present with `arrow cli agents`.

| Step | Action | What must happen |
| --- | --- | --- |
| 1. The master gives a request | In the `master-arrow` session run `arrow cli send --to=qa-approval --text='Check the agent list after approval from the owner'`. Save the request UID as `TASK_UID`. | The agent sees an incoming `request` with this UID. |
| 2. The agent asks for permission | In the `qa-approval` session run `arrow cli take --message_id="$TASK_UID"`, then `arrow cli send --to=master-arrow --steer --parent_uid="$TASK_UID" --text='May I check the agent list on the local install?'`. Save the UID of the note as `ASK_UID`. | The master gets a `steer` tied to the request. The agent waits for the decision. |
| 3. The master writes to the owner | In the master session run `arrow cli send --to=telegram --steer --parent_uid="$ASK_UID" --text='**Project:** Arrow<br>**Asks:** qa-approval<br><br>May I check the agent list on the local install?'`. Save the UID of the note as `NOTE_UID`. | The private Telegram chat shows the project, the exact address of the asker, the action, the environment and the question. The service author `master-arrow` stands apart. |
| 4. The owner decides | Answer in Telegram **with Reply to this question**, for example "Allowed" or "Not allowed". The master reads `arrow cli inbox` and saves the UID of the decision as `DECISION_UID`. | The master sees a `steer` from `telegram` with the text of the decision and `parent_uid=NOTE_UID`. |
| 5. The master passes the decision on | In the master session run `arrow cli send --to=qa-approval --steer --parent_uid="$DECISION_UID" --text='The owner allowed the check'`, or pass the refusal. | The original agent reads the decision in `arrow cli inbox`. The original request stays open, `responded_at` and `response_id` are empty. |
| 6. The agent acts on the decision | After permission, the agent runs `arrow cli agents`. After a refusal it reports that it skipped the check. After the check, the agent returns the result with `send --reply_to="$TASK_UID"` and the master acknowledges it with `ack` by the UID of the result. | The action runs only in the permission branch. The original request completes after a separate result. |

Run both branches on separate requests. In the report put the install address, the version, the request UID, the notes to the owner, the decisions and how they were passed to the agent. Check the chain and the shared `request_id` in the history. The scenario checks approval through Arrow messages. The Codex system permission window needs a separate scenario.

## Automated checks

`make -C server test-integration` checks the route of a request and of both decisions over HTTP, with a temporary SQLite and local stubs for Telegram and Codex.

`make test` runs the tests of the server and the client. The old `make -C archive/test integration` was written for the previous API and the built-in `CODEX_BINARY=stub`, which the current server rejects. Its result does not apply to the current version.

For a check without live messages, run the server on another loopback port with a temporary SQLite, a separate Codex-compatible test process and a local Telegram stub. For a CLI built separately, check the address before the first write: an ordinary CLI build from the same checkout talks to the main install by default. Use only disposable configs, ports and databases. Success on stubs confirms the requests and the changes in SQLite. Real session resume and Markdown rendering need a live run.

## One-binary install

A check of the path "build, install, update, roll back". The process is described in [DEPLOY.md](DEPLOY.md). Tests run in a separate `ARROW_HOME` on another port; the working install on 8090 is not touched. Build and run only with the owner's permission.

| Stage | What to do | Success means |
| --- | --- | --- |
| T0. Distribution | `make dist VERSION=x.y.z` builds the archives, `checksums.txt`, `latest` and `install.sh`. | The binary runs without Go in `PATH` (`env -i`), and `otool -L` lists only system libraries. |
| T1. Install | Serve `dist` with `python3 -m http.server -d dist 8099` and install: `ARROW_HOME=/tmp/ah ARROW_PORT=8191 ARROW_SOURCE=http://localhost:8099 sh dist/install.sh`. | One process under launchd, `GET /api/v1/status` answers 200, the skill appeared in both clients, the window opens and passes the first start. |
| T2. Install again | The same command once more. | Nothing breaks and nothing is duplicated; the database and `config.env` are intact. |
| T3. Update | Build version 2, put it in `dist`, run `arrow update`. | The version changed, the data is in place, the skill is updated, an active `claude -p` turn is not cut off silently. |
| T4. Rollback | Build a deliberately broken version 3, run `arrow update`. | The status check failed, version 2 came back, the database is unchanged. |
| T5. Your own Mac, no traces | Copy `arrow.db` and `config.env`. Remove the binary, the launchd job and `~/.arrow` completely. Install from `dist` with a stripped `PATH` (no Go, no `jq`), from another folder, with no clone in sight. | The install passes without Go, `jq` or a clone, and behaves as in T1. Cost: the working Arrow disappears, and agents must be registered again or the database restored from the copy. Done last, after T1-T4. |
| T6. Move the install | Move the database from the old install folder to `~/.arrow/data` on a copy, then on the live install by the owner's decision. | The same agents and conversation show in the window. |
