package app

const helpText = `Arrow - поручения между агентами.

  arrow
      Окно Arrow в терминале: вкладки Главная, Поручения, Агенты и Настройки.
      ←→ переключают вкладки, Enter выполняет действие, подписанное внизу, h открывает справку.

` + manageHelp + `

Операции: arrow cli COMMAND [флаги]
Список команд: arrow cli --help
`

const cliHelp = `Arrow CLI — поручения между зарегистрированными агентами.

  arrow cli register [--agent_key=АДРЕС --role=РОЛЬ [--harness=codex|claude] [--session_id=ID --cwd=ПАПКА] [--description=ОПИСАНИЕ]]
      Регистрирует указанную сессию или текущую по CODEX_THREAD_ID / CLAUDE_CODE_SESSION_ID.
      Текущая сессия берёт папку запуска; чужой сессии по ID нужен --cwd.
      Без флагов открывается диалог.
  arrow cli agents
  arrow cli send --to=agent-2 [--to=agent-3] [--parent_uid=UUID] [--timeout_seconds=N] (--text=TEXT | --text-file=PATH)
  arrow cli send --to=agent-2 --steer [--parent_uid=UUID] (--text=TEXT | --text-file=PATH)
  arrow cli send --reply_to=UUID (--text=TEXT | --text-file=PATH)
  arrow cli send --to=telegram --steer [--parent_uid=UUID] --text=TEXT
  arrow cli inbox [--after=КУРСОР] [--limit=N]
  arrow cli history [--after=КУРСОР] [--limit=N] AGENT_KEY
  arrow cli take --message_id=ID
  arrow cli ack --message_id=ID
  arrow cli timeouts [--after=КУРСОР] [--limit=N]

--text-file=- читает stdin. Итоговый ответ требует ACK.
--steer ограничен сервером до 256 символов и обходит очередь задач.
send --reply_to=UUID отправляет итог автору поручения и завершает его.
send --to=АДРЕС --steer отправляет промежуточную реплику без завершения поручения.
Разрешение владельца запрашивают через --to=master-arrow --steer. Ответы из Telegram получает мастер.
--parent_uid=UUID задаёт источник отправки: его UID сохраняется в parent_uid, request_id копируется.
Новый request без родителя получает отдельный UUID request_id; steer остаётся без цепочки.
Итог наследует request_id и записывает UID исходного сообщения в parent_uid.
inbox и history не принимают поручение и не подтверждают ответ.
Адрес сервера общий для установки. В .arrow/config.yaml хранится формат text/json.
Команды сообщений передают текущую сессию через X-Session-Key.
Для изменения роли повторите register из той же беседы с тем же agent_key.
При неизвестном исходе проверьте историю; автоматических повторов нет.
`
