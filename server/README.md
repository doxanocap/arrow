# Arrow server

Local HTTP API for requests and personal replies between agents. Only the server opens SQLite. For message operations the CLI sends `X-Session-Key: codex=<CODEX_THREAD_ID>`. The server loads the agent from the registry and checks to whom a message is addressed. The local API works without a Bearer token.

## Swagger and running

From the Arrow root:

```sh
make -C server docs
make -C server run ENV=dev
```

On the default local port open the [Swagger UI](http://127.0.0.1:8090/swagger/index.html) or the [JSON](http://127.0.0.1:8090/swagger/doc.json). `swag fmt` and `swag init` take the schemas from the Go models and the controller annotations. The build embeds the result from `server/docs/` into the binary. The `build-swagger` command also runs `docs`.

Required settings: `ENVIRONMENT`, `HOST`, `PORT`, `SQLITE_PATH`, `TIMEOUT_CHECK_INTERVAL`. `CODEX_BINARY`, `CODEX_REQUEST_TIMEOUT` and the Telegram settings (`TELEGRAM_HOST`, `TELEGRAM_TOKEN`, `TELEGRAM_REQUEST_TIMEOUT`, `TELEGRAM_POLL_TIMEOUT`, `TELEGRAM_OWNER_ID`, `TELEGRAM_MASTER`) have defaults or can stay empty: Telegram is on only when `TELEGRAM_TOKEN` and `TELEGRAM_OWNER_ID` are set. For a local run set `HOST=127.0.0.1`. [Example environment](.example.env)

The optional `LOG_FILE` in the profile's environment file sets a path where `slog` writes together with stderr. The logger is initialized after the configuration is loaded.

Another binary can run the server through the public package [engine](engine/engine.go): `engine.Serve(ctx, engine.Config{...})` takes every value through the structure and stops when the context ends. Internal packages stay closed.

## Templates

The master prompt and the Telegram status and result formats are in [templates.yaml](templates.yaml). The file is embedded into the binary (`go:embed`), so no path is needed. The optional `TEMPLATES_PATH` replaces it with another file; restart the process after changing it, no rebuild is needed. The package [templates](internal/pkg/templates/config.go) loads the templates at start, after the configuration and before the database and clients; `Load` returns `Template` by value, and the Codex client and the resolver get the whole structure as a copy. Unknown YAML keys are rejected at start.

`master.instruction_prompt` sets the role and duties of the master. Arrow passes it as `developerInstructions` when a session is created or resumed. `agent.message` sets the format of the message that Arrow delivers to a Codex or Claude session; arguments: type, message ID, author address, text. The Telegram templates keep the same argument order, with the author as the first. The clients only pass the ready text. The first turn of a new session with `READY` is set in code. The general workflow and examples are in the [Arrow skill](../docs/SKILL.md).

## Exchange

1. `POST /api/v1/private/agents` links the UUID of an existing session to an agent address.
2. `POST /api/v1/private/messages/send` with `to` creates a separate message for each recipient. The optional `timeout_seconds` sets the period from which the server computes `timeout_at`. The shared dispatcher for Codex and Telegram delivers the requests, notes and replies from `inbox`.
3. The recipient takes a request with `take`, then calls the same `send` with `reply_to`. The server stores the result and completes the request in one transaction. Completing it again returns `conflict` in `results[]`.
4. The author of a request acknowledges a reply by the reply ID with `ack`. `received_at` and `responded_at` record the recipient's actions, `ack_at` records the acknowledgement. Reading the inbox keeps the timestamps unchanged.

SQLite stores `agents`, `messages`, `inbox` and the `telegram` table with the polling cursor and the message links. One [initial migration](migrations/sqlite/001_init.sql) creates all tables.

The steps for checking the installed CLI, SQLite and Telegram are in the [testing guide](../docs/TESTING.md).

## Sources

[Dependency assembly](internal/app/api/app.go) · [Routes](internal/io/api/routes.go) · [Message operations](internal/domain/service/messages) · [SQLite repository](internal/repo/sqlite) · [Codex client](internal/clients/codex/client.go).
