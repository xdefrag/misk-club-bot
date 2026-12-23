# AGENTS.md

Контекст для агентов в этом репозитории. Документы на русском; пользовательские тексты тоже на русском.

## Что это

Один Go-сервис `misk` (`cmd/misk`): Telegram-бот, публичный сайт, Telegram Mini App и SQLite в одном бинарнике. Миграции, HTML-шаблоны и статика встроены в бинарник через `go:embed`.

## Команды

```sh
go vet ./...
go test ./...
go test ./internal/bot -run 'TestName' -count=1   # один тест
golangci-lint run ./...                            # CI использует v2.15.0
go run ./cmd/misk serve                            # локальный запуск с переменными окружения
docker build -t misk-club-bot:local .
```

Локальная тестовая среда: `cp deploy/.env.example deploy/.env`, заполнить токен, затем
`docker compose -f deploy/docker-compose.test.yml up -d --build`.
Тесты не ходят в Telegram и не требуют токена: используется фейковый клиент и временные SQLite-базы.

Архив встреч: `deploy/archive/meetings.json`, афиши — в `deploy/archive/posters` (в git не попадают).
`misk archive import deploy/archive` идемпотентен по дате встречи; повторный запуск обновляет записи.
Содержание игры «Секретные знания»: `deploy/games/knowledge.json` (каталог `deploy/games/` исключён из git и Docker, не коммитить); импорт — `misk games import <файл>`, нужен только `MISK_DATA_DIR`, повторный запуск обновляет уровень и заменяет реплики, не трогая попытки и очки. Реплики, ответы и слова-маячки не переносить в код, тесты, документацию и тексты коммитов.

## Границы кода

- SQL — только в `internal/store`, через Squirrel-хелперы (`getSelect`, `selectSelect`, `execSQL`, `insertRow`, `updateRow`, `updateRowBy`) и транзакции `inTx`. Линтер `forbidigo` запрещает прямые `ExecContext`/`GetContext`/`SelectContext`; `//nolint:forbidigo` допустим только в этих хелперах (`internal/store/store.go`) и для `VACUUM INTO`.
- Telegram — только через `internal/telegram`; логика бота — `internal/bot`; сайт и Mini App — `internal/site`; пользовательские тексты — из базы через `internal/texts`.
- HTML сайта: `internal/site/templates/*.html`; CSS: общий `internal/site/static/base.css` + `style.css` (сайт) или `miniapp.css` (Mini App); JS сайта: `internal/site/static/miniapp.js` (Mini App), `internal/site/static/persona.js` (общий проигрыватель персон, подключается только вместе с `game.js` на `/app/games/knowledge`), `internal/site/static/game.js` (только `/app/games/knowledge`) и `internal/site/static/postgen.js` (`/postgen`). Всё встроено в бинарник, изменения требуют пересборки.
- Встроенные персоны лежат в `internal/persona/builtin/<slug>/` (`persona.json`, `clips.json`, `still.png`, `anims.png`). Пакет `internal/persona` — листовой: он не импортирует другие внутренние пакеты. Картинки персон отдаются по `/static/personas/{slug}/{file}` (`still.png` и `anims.png`).
- Тексты пользователей хранятся в таблицах `template` и `template_version`, версии неизменяемы. Новый текст — это миграция (`INSERT` в обе таблицы) + загрузка в коде (`loadAppTexts` для сайта, `render`/`button` для бота) + обновление ожидаемого количества шаблонов в `TestSeedSettingsAndTemplates` (сейчас 391). `texts.ValidateAll` проверяет шаблоны при старте.
- Миграции — goose, `internal/store/migrations/*.sql`, применяются при каждом `store.Open`. Это касается и `misk backup`, и `misk archive import`, и `misk games import`: для операций на проде используйте тот же образ, что работает в проде, иначе схема будет мигрирована новой версией.

## Конфигурация и Telegram

- Переменные окружения читаются напрямую, без dotenv. `MISK_ENV=test|production`; для production обязательны `MISK_ALLOW_PRODUCTION=yes` и `MISK_PUBLIC_URL`; для `serve` нужен `TELEGRAM_BOT_TOKEN`.
- `CLUB_CHAT_ID`/`CLUB_CHANNEL_ID` принимаются и в положительном виде из клиента, и в виде `-100…`; положительные нормализуются в коде.
- Режим бота: `MISK_TELEGRAM_MODE=webhook` (prod и staging) или `polling` по умолчанию. При старте приложение само вызывает `setWebhook` на `MISK_PUBLIC_URL + /telegram/webhook`; эндпоинт принимает только `POST`, проверяет `X-Telegram-Bot-Api-Secret-Token` и ограничивает тело 1 МиБ. Пока webhook активен, `getUpdates` отвечает 409.
- Права администратора: `getChatAdministrators` для чата **или** канала клуба, кэш на 5 минут. Не-админ получает отказ на любые admin-действия, включая callback-кнопки.
- Mini App: HTML `/app*` всегда рендерится, но без Telegram `initData` JS скрывает содержимое и показывает «Не авторизован». `/api/miniapp/*` требует заголовок `X-Telegram-Init-Data` (HMAC по токену бота, `auth_date` не старше 15 минут) и членство в чате или канале.

## Сайт и кэш

- Публичные страницы: `/`, `/archive`, `/archive/{slug}`; маршруты `/app*` и `/postgen` всегда `noindex`.
- Статика отдаётся с `Cache-Control: public, max-age=86400` и кэшируется Cloudflare. URL `miniapp.js`, `persona.js`, `game.js`, `postgen.js` и картинок персон (`/static/personas/...`) содержат хэш содержимого (`?v=…`, считается в `site.New`), поэтому правки автоматически сбрасывают кэш. CSS инлайнится в HTML; `--loader` заставки `site.New` добавляет в CSS сайта и Mini App из `anims.png` персоны `lemur`. Если добавляете ещё один статический файл, версионируйте его URL так же.
- Перед origin стоит Cloudflare: `misk.club` и `staging.misk.club`. Прямые запросы к `misk.club:80/443` отбиваются nftables (разрешены только диапазоны Cloudflare), поэтому проверяйте сайт по доменам.

## Деплой — важно

- Push в `master` автоматически деплоит **staging** (`.github/workflows/deploy.yml`). Не пушьте в `master` без необходимости.
- **Прод деплоить только по явной команде пользователя.** Самостоятельно не создавайте `v*`-теги и не запускайте prod-деплой.
- Релиз: тег `vX.Y.Z` собирает образ, но не деплоит прод. Прод — ручной запуск:
  `gh workflow run deploy.yml --ref master -f tag=vX.Y.Z`
  или на хосте `sudo /opt/misk/deploy.sh prod vX.Y.Z`. Прод закреплён в `/opt/misk/.env` (`IMAGE_TAG`).
- Номер версии — по [SemVer](https://semver.org/lang/ru/), от последнего тега. Публичный API здесь — сценарии пользователей и админов, адреса страниц и HTTP API, команды `misk`, переменные окружения и формат данных.
  - **PATCH** (`0.8.0` → `0.8.1`) — по умолчанию: исправления, оформление, тексты, анимации, внутренние правки без новых возможностей.
  - **MINOR** (`0.8.1` → `0.9.0`) — новая обратно совместимая возможность: сценарий, страница, команда, настройка. PATCH обнуляется.
  - **MAJOR** (`0.9.0` → `1.0.0`) — несовместимое изменение или объявление API стабильным. MINOR и PATCH обнуляются. Пока версия `0.y.z`, несовместимое изменение поднимает MINOR.
  - **MINOR и MAJOR поднимать только с согласия пользователя**: до создания тега назвать номер и причину и дождаться ответа. Команда «на прод» таким согласием не считается. Если сомневаетесь между PATCH и MINOR — спросите.
  - Выпущенный тег не переносить и не переиспользовать: исправление выходит новой версией.
- Реальная топология хоста — Ansible в `infra/` и файлы в `/opt/misk`. `deploy/docker-compose.prod.yml` и `deploy/Caddyfile.example` — устаревшие локальные примеры, не конфиг прода.
- Ansible запускается из `infra/`:
  `ansible-playbook site.yml --vault-password-file vault-pass.sh --check --diff`, затем без `--check`.
  Секреты — `infra/group_vars/all/vault.yml` (ansible-vault, в git не попадает); пароль vault лежит в macOS Keychain (`misk-ansible-vault`), пароль sudo для `deploy` — `misk-deploy-sudo`; `infra/vault-pass.sh` отдаёт пароль vault.
- Staging одноразовый: таймер `misk-sync-staging.timer` (04:30 UTC) заменяет его базу снимком прода. Ручной запуск: `sudo /opt/misk/sync-staging.sh`.
- Бэкапы только прода: `misk-backup.timer` (03:30 UTC) → `/var/backups/misk`. `misk backup` требует только `MISK_DATA_DIR`, токен бота не нужен.

## Документы

- `docs/scenarios-and-rules.md` — правила для пользователей: встречи, заявки, отметки участия, анкета, сайт и Mini App.
- `docs/architecture.md` — устройство сервиса: пакеты, обработка обновлений, планировщик, тексты, журнал.
- `docs/data-model.md` — сущности, таблицы, состояния, настройки.
- `docs/design-site.md` — токены и страницы сайта.
- `docs/pixel-characters.md` — пиксельные персонажи и персоны: файлы, `persona.json`, `clips.json`, генерация, отрисовка, анимация, замена персоны в уровне.
- `docs/host-runbook.md` — тестовая среда, деплой, бэкапы, восстановление, архив.
- `infra/README.md` — Ansible, секреты, firewall.

Документация описывает только то, как сервис работает и как его запускать. Статусы работ, даты проверок и планы в неё не добавлять: история разработки остаётся в git.
