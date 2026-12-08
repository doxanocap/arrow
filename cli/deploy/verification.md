> Исторический результат 04.11.2026. После упрощения 06.11 используются два
> shell-скрипта в `cli/deploy/` и команды через `arrow deploy`. Описанные ниже wrapper/check
> scripts удалены; этот отчёт не подтверждает текущую версию запуска.

# Проверка локального стенда · 2026-11-04

## Актуальная реализация: компонентные Makefile и shell

У server/, cli/ и desktop/ собственные Makefile с build/run/test. Для server
есть build-vendor/build-swagger, для desktop — check, dev, build-package,
build-dist, build-api/build-design и явные fixture-проверки Electron.
Корневые сборочные цели делегируют этим файлам; runtime управляется shell-скриптами
common/build/exec/stand/compose/checks в deploy/local/. Python-launcher удалён.

Проверено в /bin/bash 3.2.57:

| Команда / сценарий | Результат |
| --- | --- |
| help/dry-run Makefile всех трёх компонентов | Цели существуют, делегирование корректно |
| `make build-server build-cli` | Оба executable собраны компонентными Makefile |
| `make -C desktop check` | Typecheck прошёл |
| `make build-stand`, затем `make up` | Сборка через Makefile компонентов и запуск через launchd прошли |
| `/bin/bash deploy/local/checks.sh` | PASS: ready/not-ready, повторный up, независимость Electron, rollback build/activation, чужой порт, down/up, SQLite/config, SHA-256 и права secrets |
| `make compose-config`, `make build-compose`, `make compose-up` | Config valid, настоящий образ собран, контейнер healthy |
| `make compose-down` | Контейнер остановлен, native сохранён |
| `make cli ARGS='timeouts --limit 1'` | Корректная пустая страница от настоящего API |
| Ограничение времени launchctl | На собственном sleep-child проверены timeout и отсутствие широкого kill |
| Контролируемый отказ Go | Ошибка сборки с путём build.log; активная версия и API сохранены |

Финальный полный shell-check: `.local/check-shell.YCmyyR/`, его процессы остановлены.
Основной native release после последних проверок: `20261104T113548Z-15dac6d0`,
engine/Electron запущены, API READY на `127.0.0.1:8090`. Manifest содержит
dirty revision, хеш входов, время, SHA-256, Go 1.26.4, Node 22.14.0, Electron 45.2.1.
Закрытый release/desktop.env передаётся в main через ARROW_ENV_FILE, вне bundle.

При промежуточной сборке обнаружены ошибки типов изменяемого desktop; прежний
engine продолжал работать. Следующая проверка типов прошла. Затем snapshot
дополнен полными design/system и design/assets для новых CSS/font imports;
полная сборка после этого прошла без изменения UI-кода.

Выполнены bash -n для каждого скрипта и git diff --check. Сценарии не создавали
агентов, сообщений или Codex-сессий. Повторные unit/integration suite компонентов
и выпуск установщиков не запускались; новые зависимости не устанавливались.

## История предыдущих проходов

Среда: macOS arm64, Go 1.26.4, Node 22.14.0, установленный Electron 45.2.1,
Docker Engine 28.0.4, Compose 2.34.0-desktop.1. Новые пакеты не устанавливались.

## Native

| Проверка | Результат |
| --- | --- |
| `make up` → `make status` | Собраны engine/CLI/desktop; два отдельных launchd PID, API READY на 127.0.0.1:8090 |
| Повторный `up` | Те же PID и release при неизменённых входах, без дубликатов |
| Закрытие Electron | Engine остаётся READY; следующий up открывает Electron снова |
| Живой, но неготовый API | SIGSTOP собственного engine: PID остаётся, api_ready=false; после SIGCONT восстанавливается |
| Ошибка сборки | Контролируемый отказ Go в проверочном PATH: предыдущий release/PID/API сохранены |
| Ошибка активации | Однократный отказ bootstrap Electron: кандидат убран, прежние компоненты восстановлены |
| Чужой порт | up завершён с понятной ошибкой; listener сохранён после up и down |
| down → down → up | Идемпотентная остановка, новая жизнь процессов, тот же inode SQLite и те же байты конфигурации |
| `make restart` | Процесс engine сменился, готовность восстановилась |
| `make cli ARGS='timeouts --limit 1'` | Настоящий собранный CLI: `{"messages":[],"next_after":0}` |
| Логи | Чтение tail -F подтверждено; остановлен только процесс просмотра |
| Secrets / artifacts | 0600, ignored; токена нет в manifest/plist, SHA-256 совпадают с артефактами |
| Параллельные команды | Во время Compose up native down отклонён блокировкой; процессы не затронуты |

Выполнен `python3 deploy/local/checks.py`: финальный запуск PASS, 37.728 s.
Его отдельное состояние: `.local/check-d_lz9ham/`, процессы после проверки остановлены.
Первый вариант проверки выявил TIME_WAIT при повторном bind; проверка свободного
порта исправлена (SO_REUSEADDR + listen), затем весь цикл прошёл повторно.

Дополнительно выполнен цикл основного стенда `make down` → `make up` при живом
Compose. Контейнер сохранил ID и продолжил работать. После этого выполнены
`make restart` и повторный `make up`. Native-реестр, сообщения и связи проверены
readonly: по нулю строк; агентские регистрации и отправки не выполнялись.

Проверенный активный native release: `20261104T095917Z-4477d0b7`.
Исходники: текущий Arrow checkout, Git `6dd1477b12335795c6591b37820a95c8c77f1a93`,
dirty=true. Полные пути, fingerprint и SHA-256 трёх артефактов находятся в его
ignored `.local/releases/<id>/manifest.json`. Последующие up могут выбрать новую сборку.

## Docker Compose

| Проверка | Результат |
| --- | --- |
| `make compose-config` | Синтаксис/подстановки валидны; отдельно от запуска |
| `make compose-up` | Фактически собраны Linux API/control и scratch-образ; контейнер запущен и healthy |
| Повторный compose-up | Новый образ собран до пересоздания контейнера; API снова healthy |
| Binding / filesystem | Docker inspect: 127.0.0.1:8091, root filesystem readonly, отдельный bind data |
| Secret | Admin token не находится в Config.Env образа/контейнера; healthcheck читает secret-файл |
| Данные | В отдельной SQLite по нулю agents/messages; native БД не используется |
| `make compose-down` | Собственный контейнер/сеть удалены, данные сохранены; native PID и READY сохранены |

Контейнерная сборка/запуск действительно выполнены, это не только config-check.
Локальный Codex, его сессии и авторизация не подключались. Отправка из контейнера
не проверялась; отсутствие Codex описано как ограничение, успешная доставка не заявляется.

## Review и границы

Через dox-review проверены launchd ownership, bounded stop, порядок build/activation,
восстановление после ошибок, secret/manifest, разделение native/Compose и прежние
команды Makefile. Блокирующих дефектов на проверенных путях не осталось.

Также выполнены Python py_compile, gofmt только deploy/docker/control.go,
git diff --check, git check-ignore для конфигурации/БД/secret.
Контроль исходников компонентов по SHA-256 не выявил изменений от этой работы;
параллельно меняющиеся desktop screenshots/.checks не редактировались и исключены из входов сборки.

Не проверено: настоящая Codex-доставка, агентские инструкции и пользовательская
desktop-идентификация; visual/functional E2E desktop; неизвестная будущая миграция
схемы и её rollback; logout/reboot macOS. Ни одной реальной Codex-сессии,
агента или сообщения не создавали. Общий test/ не запускался и не менялся.

После проверок основной native-стенд оставлен работающим; Compose остановлен.
Сборки, конфигурация, обе SQLite и проверочные артефакты сохранены в deploy/.local/.

## Команды сборки и передача desktop-агенту

По следующему решению пользователя сборочные команды переименованы:
`build-cli`, `build-stand`, `build-compose`, `build-swagger`, `build-vendor`.
`make cli ARGS='…'` запускает CLI активного стенда; `local-cli` убран.

Выполнены `make build-cli`, `make build-stand`, затем `make up`:
активирован именно подготовленный release `20261104T100859Z-01647738`,
engine/Electron работают, API READY на `http://127.0.0.1:8090`.
`make build-compose` собрал образ без запуска контейнеров и без смены native PID.
`make cli ARGS='timeouts --limit 1'` вернул корректную пустую страницу.
Для остальных build-целей выполнен dry-run, генераторы повторно не запускались.

В ignored `desktop/.env` записаны ARROW_URL и действующий ARROW_ADMIN_TOKEN
активного native-стенда; права 0600. Совпадение токена с runtime проверено
без вывода значения. Desktop-агенту остаётся подключить чтение этого файла
в main; это не agent token, регистрация участников и создание сессий не выполнялись.
