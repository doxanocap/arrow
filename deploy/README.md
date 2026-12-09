# deploy

Скрипты выпуска Arrow. Запускаются из `make release VERSION=x.y.z` по порядку: `check.sh`, `dist.sh`, `verify.sh`, `publish.sh`, `push.sh`. Любой сбой останавливает выпуск, отправка в `origin` последняя и требует подтверждения.
