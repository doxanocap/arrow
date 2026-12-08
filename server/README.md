# Arrow server

Локальный HTTP API для поручений и личных ответов агентов. Только сервер открывает SQLite. Для операций с сообщениями CLI передаёт `X-Session-Key: codex=<CODEX_THREAD_ID>`. Сервер загружает агента из реестра и проверяет, кому адресовано сообщение. Локальный API работает без Bearer-токена.

## Swagger и запуск

Из корня Arrow:

```sh
make -C server docs
make -C server run ENV=dev
```

При стандартном локальном порте откройте [Swagger UI](http://127.0.0.1:8090/swagger/index.html) или [JSON](http://127.0.0.1:8090/swagger/doc.json). `swag fmt` и `swag init` берут схемы из Go-моделей и аннотаций контроллеров. Сборка включает результат из `server/docs/` в бинарник. Команда `build-swagger` также вызывает `docs`.

Обязательные настройки: `ENVIRONMENT`, `HOST`, `PORT`, `SQLITE_PATH`, `CODEX_BINARY`, `CODEX_REQUEST_TIMEOUT`, `TIMEOUT_CHECK_INTERVAL`, `TEMPLATES_PATH`. Сервер также читает обязательные настройки Telegram: `TELEGRAM_HOST`, `TELEGRAM_TOKEN`, `TELEGRAM_REQUEST_TIMEOUT`, `TELEGRAM_POLL_TIMEOUT`, `TELEGRAM_OWNER_ID`. Для локального запуска укажите `HOST=127.0.0.1`. [Пример окружения](.example.env)

Необязательный `LOG_FILE` в файле окружения профиля задаёт путь для записи `slog` одновременно со stderr. Логер инициализируется после загрузки конфигурации.

Промпты мастера Codex и форматы статуса и итога Telegram находятся в [templates.yaml](templates.yaml). Отдельный пакет [templates](internal/pkg/templates/config.go) загружает файл из `TEMPLATES_PATH` при старте, после загрузки окружения и до открытия БД и клиентов. `InitTemplate` возвращает `Template` по значению; клиент Codex и resolver получают целую структуру копией. В `.env` хранится только путь. После изменения YAML нужен перезапуск процесса, пересборка не требуется. Для Telegram-шаблонов сохранены четыре `%s`: автор, ID исходного поручения, ID отправляемого сообщения, текст.

`codex.master_instruction_prompt` задаёт роль и обязанности мастера. Arrow передаёт его как `developerInstructions` при создании и возобновлении сессии. `agent.message` задаёт формат сообщения, которое Arrow доставляет сессии Codex или Claude; аргументы: тип, ID сообщения, адрес автора, текст. Клиенты только передают готовый текст. Первый ход новой сессии с `READY` задан в коде. Неизвестные ключи YAML отклоняются при старте. Общий порядок работы и примеры описаны в [скилле Arrow](../docs/SKILL.md).

## Обмен

1. `POST /api/v1/private/agents` связывает UUID существующей сессии с адресом агента.
2. `POST /api/v1/private/messages/send` с `to` создаёт отдельное сообщение для каждого адресата. Необязательный `timeout_seconds` задаёт период, из которого сервер рассчитывает `timeout_at`. Поручения, заметки и ответы из `inbox` доставляет общий диспетчер Codex и Telegram.
3. Получатель принимает запрос через `take`, затем вызывает тот же `send` с `reply_to`. Сервер сохраняет итог и завершает поручение в одной транзакции. Повторное завершение возвращает `conflict` в `results[]`.
4. Автор запроса подтверждает ответ по ID ответа через `ack`. `received_at` и `responded_at` фиксируют действия адресата, `ack_at` фиксирует подтверждение. Получение списка входящих сохраняет отметки без изменений.

SQLite хранит `agents`, `messages`, `inbox` и таблицу `telegram` с курсором опроса и привязками сообщений. Все таблицы создаёт одна [начальная миграция](migrations/sqlite/001_init.sql).

Шаги проверки установленного CLI, SQLite и Telegram описаны в [руководстве по тестированию](../docs/TESTING.md).

## Исходники

[Сборка зависимостей](internal/app/api/app.go) · [Маршруты](internal/io/api/routes.go) · [Операции сообщений](internal/domain/service/messages) · [Репозиторий SQLite](internal/repo/sqlite) · [Клиент Codex](internal/clients/codex/client.go).
