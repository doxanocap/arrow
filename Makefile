.DEFAULT_GOAL := help

.PHONY: help install
help:
	@printf '%s\n' 'make install  Установить Arrow и запустить локальный сервер' 'arrow update  Обновить установленный CLI и сервер' 'arrow status  Показать адрес и готовность'

install:
	/bin/bash cli/deploy/local/stand.sh install
