# Институт Мискатоник

[![CI](https://github.com/xdefrag/misk-club-bot/actions/workflows/ci.yml/badge.svg)](https://github.com/xdefrag/misk-club-bot/actions/workflows/ci.yml)

Один Go-сервис `misk`: Telegram-бот, публичный сайт `misk.club`, Telegram Mini App и база SQLite в одном бинарнике. Миграции, HTML-шаблоны и статика встроены в бинарник, поэтому их изменение требует пересборки.

- Бот: встречи и анонсы в канале, заявки на вступление, опросы «Буду / Не буду», анкеты после встреч.
- Сайт: ближайшая встреча и архив прошедших.
- Mini App: афиша, архив, личные отметки участия и раздел «Моё».

## Документация

- [Правила для пользователей](docs/scenarios-and-rules.md): встречи, заявки, отметки участия, анкета, сайт и Mini App.
- [Устройство сервиса](docs/architecture.md): компоненты, обработка обновлений Telegram, планировщик, тексты, журнал.
- [Модель данных](docs/data-model.md): сущности, таблицы, состояния, настройки.
- [Дизайн сайта](docs/design-site.md): токены, страницы, адаптив.
- [Пиксельные персонажи](docs/pixel-characters.md): генерация, обработка, отрисовка.
- [Эксплуатация](docs/host-runbook.md): тестовая среда, деплой, резервные копии, восстановление, архив встреч.
- [Инфраструктура хоста](infra/README.md): Ansible, секреты, firewall.

## Структура

```
cmd/misk/          подкоманды serve, backup, healthcheck, archive import
internal/config/   переменные окружения и их проверка
internal/logx/     JSON-журнал и запись ошибок в базу
internal/store/    SQLite, миграции и все SQL-запросы
internal/texts/    шаблоны из базы и русские даты
internal/poster/   автоафиша 1080×1080
internal/telegram/ обёртка Telegram Bot API и проверка среды отправки
internal/bot/      обработка обновлений, диалоги и планировщик
internal/site/     сайт, Mini App, API и SEO
deploy/            тестовый compose, примеры окружения и архив встреч
infra/             конфигурация хоста на Ansible
docs/              документация
```

## Разработка

```sh
go vet ./...
go test ./...
golangci-lint run ./...   # CI использует v2.15.0
```

Тесты не ходят в Telegram и не требуют токена: используется фейковый клиент и временные базы SQLite.

При каждом открытии базы применяются миграции, поэтому для операций с базой прода используйте тот же образ, который работает в проде: другая версия изменит схему.

## Команды

```sh
misk serve                                   # бот и сайт (команда по умолчанию)
misk backup FILE                             # резервная копия базы через VACUUM INTO
misk healthcheck                             # запрос /healthz, код выхода 1 при сбое
misk archive import DIR                      # импорт архива встреч из каталога
misk archive import DIR --skip-posters       # только тексты, без афиш
```

`backup` и `archive import` требуют только `MISK_DATA_DIR`. Формат каталога архива описан в [инструкции по эксплуатации](docs/host-runbook.md).

## Переменные окружения

| Переменная | Назначение |
|---|---|
| `MISK_ENV` | `test` или `production`; обязательна |
| `TELEGRAM_BOT_TOKEN` | токен бота; обязателен для `serve` |
| `CLUB_CHAT_ID`, `CLUB_CHANNEL_ID` | идентификаторы чата и канала клуба; можно оставить пустыми |
| `MISK_DATA_DIR` | каталог базы; по умолчанию `./data` |
| `MISK_LISTEN_ADDR` | адрес HTTP-сервера; по умолчанию `:8080` |
| `MISK_PUBLIC_URL` | публичный адрес сайта без завершающего слеша; обязателен в production |
| `MISK_TELEGRAM_MODE` | `polling` (по умолчанию) или `webhook` |
| `MISK_WEBHOOK_SECRET` | секрет webhook; обязателен при `MISK_TELEGRAM_MODE=webhook` |
| `MISK_ALLOW_PRODUCTION` | должно быть `yes` при `MISK_ENV=production` |
| `MISK_LOG_LEVEL` | `debug`, `info` (по умолчанию) или `error` |

Идентификаторы чата и канала принимаются в виде `-100…` и в положительном виде, как их показывает клиент Telegram; положительный ID приводится к `-100…`. Когда бота добавляют в чат или канал, он пишет идентификатор этого чата в журнал событием `telegram.chat_member`.

Файлы с переменными окружения в репозиторий не попадают.

## Запуск

### Локально без Docker

```sh
export MISK_ENV=test
export TELEGRAM_BOT_TOKEN=...
go run ./cmd/misk serve
```

### Тестовая среда в Docker

1. Создайте тестового бота в `@BotFather`, тестовую супергруппу и тестовый канал.
2. Добавьте бота администратором в чат и в канал; в канале дайте право публиковать сообщения.
3. Скопируйте пример окружения и заполните токен:

   ```sh
   cp deploy/.env.example deploy/.env
   ```

4. Запустите приложение:

   ```sh
   docker compose -f deploy/docker-compose.test.yml up -d --build
   ```

5. Проверьте журнал и сайт:

   ```sh
   docker compose -f deploy/docker-compose.test.yml logs -f misk
   curl -i http://127.0.0.1:8080/healthz
   ```

6. Найдите в журнале событие `telegram.chat_member`, возьмите из него `chat_id` чата и канала, заполните `CLUB_CHAT_ID` и `CLUB_CHANNEL_ID` в `deploy/.env` и перезапустите контейнер.

В режиме `test` сайт запрещает индексацию: ответы содержат `X-Robots-Tag: noindex`, а `robots.txt` — `Disallow: /`.

## Деплой

Push в `master` автоматически деплоит staging. Прод деплоится только вручную по тегу `vX.Y.Z`. Подробности — в [инструкции по эксплуатации](docs/host-runbook.md).
