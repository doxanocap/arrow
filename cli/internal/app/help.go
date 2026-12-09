package app

const helpText = `Arrow - tasks between agents.

  arrow
      The Arrow window in the terminal: tabs Home, Requests, Agents and Settings.
      ←→ switch tabs, Enter runs the action shown at the bottom, h opens help.

` + manageHelp + `

Agent commands: arrow cli COMMAND [flags]
List of commands: arrow cli --help
`

const cliHelp = `Arrow CLI - tasks between registered agents.

  arrow cli register [--agent_key=ADDRESS --role=ROLE [--harness=codex|claude] [--session_id=ID --cwd=FOLDER] [--description=TEXT]]
      Registers the given session, or the current one from CODEX_THREAD_ID / CLAUDE_CODE_SESSION_ID.
      The current session takes the folder it runs in; another session by ID needs --cwd.
      Without flags it opens a dialog.
  arrow cli agents
  arrow cli send --to=agent-2 [--to=agent-3] [--parent_uid=UUID] [--timeout_seconds=N] (--text=TEXT | --text-file=PATH)
  arrow cli send --to=agent-2 --steer [--parent_uid=UUID] (--text=TEXT | --text-file=PATH)
  arrow cli send --reply_to=UUID (--text=TEXT | --text-file=PATH)
  arrow cli send --to=telegram --steer [--parent_uid=UUID] --text=TEXT
  arrow cli inbox [--after=CURSOR] [--limit=N]
  arrow cli history [--after=CURSOR] [--limit=N] AGENT_KEY
  arrow cli take --message_id=ID
  arrow cli ack --message_id=ID
  arrow cli timeouts [--after=CURSOR] [--limit=N]

--text-file=- reads stdin. A final reply needs an ACK.
--steer is limited by the server to 256 characters and skips the task queue.
send --reply_to=UUID sends the result to the author of the request and completes it.
send --to=ADDRESS --steer sends an interim note without completing the request.
Ask the owner for permission with --to=master-arrow --steer. The master receives Telegram replies.
--parent_uid=UUID sets the source of the send: its UID is stored in parent_uid and request_id is copied.
A new request without a parent gets its own request_id; a steer stays without a chain.
A result inherits request_id and stores the UID of the original message in parent_uid.
inbox and history do not take a request and do not acknowledge a reply.
The server address is shared by the installation. .arrow/config.yaml holds the text/json format.
Message commands pass the current session in X-Session-Key.
To change a role, run register again from the same chat with the same agent_key.
If the outcome is unknown, check the history; there are no automatic retries.
`
