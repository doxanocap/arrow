# Местный dev-стенд

```sh
make install   # Первая установка из корня Arrow
arrow update   # Последующие обновления из любой папки
arrow status
arrow cli agents
```

`arrow update` собирает текущий checkout, запускает сервер, проверяет `GET /api/v1/agents` и устанавливает CLI той же сборки в `~/.local/bin/arrow`. launchd управляет процессом сервера. Если он уже работает, обновление перезапускает его с той же SQLite. При ошибке активации launcher восстанавливает предыдущий запуск. Для установки нужны checkout и Go. Если в checkout есть `desktop/`, сборщик также включает Electron.

`arrow status` показывает адрес, `api_ready` и SHA-256 артефактов. `arrow engine logs` открывает логи, `arrow deploy down` останавливает сервер. После остановки его можно запустить через `arrow update`.

В нативном стенде launchd пишет stdout и stderr сервера в `.local/releases/current/engine.log`. Ошибки worker содержат имя задачи и причину. При прямом запуске путь к дополнительному файлу `slog` задаётся через `LOG_FILE` в [файле окружения сервера](../../server/.example.env).

`make install` и `arrow update` обновляют сборку в `.local/releases/current/`.
SQLite всегда находится в `.local/data/arrow.db`. При первом переходе на этот
путь launcher останавливает сервер и переносит файл активной базы. Следующие
обновления открывают ту же базу с сохранёнными регистрациями и сообщениями.

### Сброс dev-базы

При несовместимом изменении `001_init.sql` локальную базу можно создать заново. Это удалит регистрации, переписку и курсор Telegram. После обновления нужные сессии придётся зарегистрировать снова.

Из корня Arrow остановите нативный стенд через `arrow deploy down`. После остановки удалите `cli/deploy/.local/data/arrow.db` и оставшиеся файлы `arrow.db-wal`, `arrow.db-shm` рядом с ним. Затем выполните `arrow update`: Goose применит начальную схему в новом файле. Конфигурация стенда хранится отдельно.

## Конфигурация и сборки

| Путь в cli/deploy/ | Назначение |
| --- | --- |
| .local/config.env | Общие настройки и TOKEN, права 0600; каталог 0700 |
| .local/templates.yaml | Редактируемые промпты Codex и форматы Telegram |
| .local/data/arrow.db | Постоянная SQLite |
| .local/releases/current/ | Активная сборка, runtime.json и логи |
| .local/releases/next/ | Результат `arrow deploy build` до активации |
| .local/current.json | Активная сборка |
| .local/launchd/ | Только собственные процессы |

При первой установке launcher копирует `.env.example` в закрытый `.local/config.env`. Пара `HOST` и `PORT` задаёт общий адрес сервера. После изменения конфигурации выполните `arrow update`. Launcher передаёт серверу путь к SQLite и выбор клиента Codex. CLI читает адрес активной сборки независимо от текущей папки. Папка может задавать формат вывода.

Для обмена нужен `codex`. Регистрацию и отправку выполняют отдельными командами CLI.
Настройки `TELEGRAM_*` задаются в `.local/config.env` по `.env.example`.
`TELEGRAM_REQUEST_TIMEOUT` должен быть больше `TELEGRAM_POLL_TIMEOUT`.

`TEMPLATES_PATH` задаёт путь к внешнему YAML. Launcher считает относительный путь от каталога установки `.local/` и передаёт абсолютный путь в `runtime.json`. При первом запуске с `TEMPLATES_PATH=templates.yaml` он копирует [серверный образец](../../server/templates.yaml) в `.local/templates.yaml`; существующий файл при обновлении сохраняется. В старый `config.env` ключ добавляется при следующем запуске launcher. Сервер читает YAML один раз при старте: изменение текста требует перезапуска процесса, без пересборки бинарника.

## Сессия Claude Code

Регистрация из самой сессии Claude: `arrow cli register --harness=claude --agent_key=claude-worker --role=reviewer`. CLI берёт UUID из `CLAUDE_CODE_SESSION_ID`, который Claude передаёт своим командам, и рабочую папку текущего процесса.

Доставка не требует настройки. Engine ищет сессию в реестре Claude Code `~/.claude/sessions/<PID>.json`:

- процесс сессии жив: сообщение пишется в его сокет `messagingSocketPath`, статус `unknown`, приём виден по `take`;
- процесса нет: engine запускает `claude -p --resume <UUID>` в папке агента и не ждёт завершения, статус `queued`.

Claude не запрещает второй процесс в открытой сессии, поэтому `-p` запускается только для закрытой. `CLAUDE_BINARY` задаёт путь к `claude`, если его нет в `PATH` engine; `CLAUDE_SESSIONS_DIR` меняет каталог реестра. Формат реестра и сокета не документирован и проверен на `2.1.337`.

## Опциональный местный Docker API

`arrow deploy up/down/build --runtime=docker`, `arrow status --runtime=docker`,
`arrow engine logs --runtime=docker`. Docker host только local unix socket.
Образ arrow-api, Compose project arrow-dev, порт 127.0.0.1:8091, отдельный volume
и .local/docker.env. down не удаляет volume. Status показывает контейнеры, не API
readiness. Клиентам Docker URL/TOKEN задаются явно; это не native-состояние.
Codex executable и пользовательские сессии в контейнер не подключены.

Docker-сборка копирует `server/templates.yaml` в `/config/templates.yaml` образа. В `.local/docker.env` хранится `TEMPLATES_PATH=/config/templates.yaml`; Compose монтирует исходный YAML по этому пути только для чтения. После изменения файла достаточно перезапустить контейнер. Бинарник и образ для изменения текста пересобирать не нужно.

## Проверки

После обновления сверяйте `api_ready`, контрольные суммы CLI и маршруты в Swagger. Для сценариев обмена и Telegram используйте [руководство по тестированию](../../docs/TESTING.md). Оно указывает, какие записи и состояния проверять и какие старые тесты используют прежний API. [Архив результатов](verification.md)
