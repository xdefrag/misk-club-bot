# Институт Мискатоник

Проект цифровой инфраструктуры закрытого русскоязычного книжного и дискуссионного клуба в Белграде:

- Telegram-бот для управления встречами;
- публичный сайт с афишей, архивом встреч и переходом в Telegram;
- Telegram Mini App и заявки — следующие этапы.

## Документация

- [Сценарии использования и правила](docs/scenarios-and-rules.md)
- [Логическая модель данных](docs/data-model.md)
- [Технологическое исследование и базовая архитектура](docs/technology-research.md)
- [План реализации этапов 4–5: бот и сайт](docs/plan-stage-4-5.md)

## Состояние

Этапы 1–3 завершены: логика, модель данных и технологическая архитектура описаны и согласованы.

Этапы 4–5 реализованы в одном приложении `misk`: бот на long polling, сайт, общая база SQLite, миграции, шаблоны, журналы, Docker-файлы. Автоматические тесты проходят.

Шаг 2 плана — проверка допущений Telegram в тестовой среде — требует тестового бота, чата и канала и выполняется вместе с пользователем. Его результаты нужно записать в раздел «Известные особенности Telegram» ниже.

## Архитектура

Одно приложение на Go, одна база SQLite:

```
cmd/misk/main.go          подкоманды serve, backup, healthcheck
internal/config/          переменные окружения и проверка
internal/logx/            журнал запроса и запись ошибок
internal/store/           SQLite, миграции, SQL-запросы
internal/texts/           шаблоны из базы и русские даты
internal/poster/          афиша-заглушка 1000×1000
internal/telegram/        обёртка Telegram и проверка среды
internal/bot/             обновления, диалоги, права администратора
internal/site/            страницы сайта, SEO, CSS
deploy/                   compose-файлы, примеры env и Caddyfile
```

SQL находится только в `internal/store`. Обращения к Telegram — только через `internal/telegram`. Тексты для пользователя — только из базы через `internal/texts`.

### Команды

```sh
misk serve        # бот и сайт
misk backup FILE  # резервная копия базы через VACUUM INTO
misk healthcheck  # запрос /healthz, код 1 при сбое
```

### Переменные окружения

| Переменная | Назначение |
|---|---|
| `MISK_ENV` | `test` или `production`, обязательна |
| `MISK_ALLOW_PRODUCTION` | должна быть `yes` при `MISK_ENV=production` |
| `TELEGRAM_BOT_TOKEN` | токен бота, обязателен |
| `CLUB_CHAT_ID` | идентификатор чата клуба |
| `CLUB_CHANNEL_ID` | идентификатор канала клуба |
| `MISK_DATA_DIR` | каталог базы, по умолчанию `./data` |
| `MISK_LISTEN_ADDR` | адрес HTTP-сервера, по умолчанию `:8080` |
| `MISK_PUBLIC_URL` | адрес сайта без завершающего слеша; обязателен в production |
| `MISK_LOG_LEVEL` | `debug`, `info` или `error`; по умолчанию `info` |

Файлы с переменными окружения не коммитятся. Идентификаторы чата и канала можно оставить пустыми при первом запуске: бот пишет идентификатор в журнал событием `telegram.chat_member`, когда его добавляют в чат или канал.

## Запуск тестовой среды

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

6. Добавьте бота в чат и канал, найдите в журнале `chat_id` и заполните `CLUB_CHAT_ID` и `CLUB_CHANNEL_ID`, перезапустите контейнер.

Без Docker:

```sh
export MISK_ENV=test
export TELEGRAM_BOT_TOKEN=...
export MISK_DATA_DIR=./data
go run ./cmd/misk serve
```

В тестовой среде сайт отдаёт `X-Robots-Tag: noindex`, а `robots.txt` содержит `Disallow: /`.

## Бот

Администратор работает с ботом в личном диалоге. `/start` показывает меню. Кнопка «Новая встреча» запрашивает дату в формате `ДД.ММ.ГГГГ` или `ДД.ММ.ГГГГ ЧЧ:ММ`; без времени используется `meeting.default_time` (по умолчанию 19:00 Белград). После создания в канал публикуется фото с афишей-заглушкой и подписью.

Меню встречи позволяет изменить дату и время, название и описание, добавить и удалить темы, изменить место, заменить афишу, обновить публикацию, отменить встречу, удалить анонс и опубликовать его снова. Каждое действие пишется в `audit_entry` в той же транзакции, что и изменение.

Название встречи задаётся кнопкой «Изменить название», описание — кнопкой «Изменить описание». Описание необязательно: в запросе есть кнопка «Пропустить». Название и описание показываются в анонсе, карточке встречи и на сайте.

Во время запроса данных (дата, название, описание, тема, место, афиша) под сообщением есть кнопка «Отмена». Она сбрасывает ввод и возвращает в меню встречи, а для новой встречи — в главное меню.

Место по умолчанию — «Чердак Чая». Оно показывается в карточке встречи и на сайте, если у встречи не задано другое место.

Темы в карточке и анонсе выводятся списком с чередующимися точками: нечётные — ●, чётные — ○.

Права администратора проверяются через `getChatAdministrators` для чата и канала и кешируются на 5 минут. Пользователь без прав получает отказ.

## Сайт

| Маршрут | Страница |
|---|---|
| `GET /` | ближайшая встреча, архив, ссылки на бота и канал |
| `GET /meetings/{slug}` | страница встречи |
| `GET /media/posters/{id}` | афиша |
| `GET /robots.txt`, `GET /sitemap.xml` | правила для поисковиков |
| `GET /healthz` | проверка базы |
| остальные адреса | 404 |

Встреча видна на сайте, если у неё есть активная публикация в канале или источник записи `manual`. Так архивные встречи можно вносить без публикации в канал.

## Резервное копирование и восстановление

Создать копию:

```sh
# локально
MISK_ENV=test TELEGRAM_BOT_TOKEN=dummy ./misk backup ./backup.db

# в контейнере
docker compose -f deploy/docker-compose.test.yml exec misk /misk backup /data/backup.db
```

Восстановление:

1. Остановите приложение.
2. Замените файл базы копией и удалите файлы WAL:

   ```sh
   docker compose -f deploy/docker-compose.test.yml down
   # скопируйте backup.db в том misk-test-data как misk.db
   ```

3. Запустите приложение и проверьте данные на сайте.

Способ проверен автоматическим тестом `TestBackupAndRestore`: база создаётся, копируется через `VACUUM INTO`, открывается из нового каталога, встреча и темы читаются.

## Ввод архивной встречи

Архивная встреча видна на сайте без публикации в канале, если у неё `source = 'manual'` и время начала в прошлом. Пример SQL:

```sql
BEGIN;
INSERT INTO meeting (slug, starts_at, local_date, local_time, tz, place, title, description, status, source, created_at, updated_at)
VALUES (
    '2024-01-20',
    CAST(strftime('%s', '2024-01-20 19:00:00+01:00') AS INTEGER),
    '2024-01-20',
    '19:00',
    'Europe/Belgrade',
    'Чердак Чая',
    'Название архивной встречи',
    'Необязательное описание',
    'scheduled',
    'manual',
    unixepoch(),
    unixepoch()
);
INSERT INTO meeting_topic (meeting_id, position, text)
VALUES (last_insert_rowid(), 1, 'Тема архивной встречи');
COMMIT;
```

## Правка шаблона

Шаблоны хранятся в `template_version`; текст версии неизменяем. Новая редакция — новая версия, старая деактивируется. Триггер запрещает менять текст, автора, время и номер версии, но разрешает менять `is_active`.

```sql
BEGIN;
UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND is_active = 1;

UPDATE template
SET allowed_vars = '["ClubName","Weekday","Date","DateNumeric","Time","Place","Topics","Title","Description"]'
WHERE key = 'announcement';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'announcement',
    (SELECT MAX(version) + 1 FROM template_version WHERE template_key = 'announcement'),
    '{{if .Title}}{{.Title}}{{else}}TBD{{end}}
{{if .Description}}
{{.Description}}
{{end}}
📅 {{.DateNumeric}} {{.Time}}
📍 {{if .Place}}{{.Place}}{{else}}<a href="https://t.me/cardak_caja/670">Чердак Чая</a>, Белград{{end}}

Темы

{{if .Topics}}{{.Topics}}{{else}}TBD{{end}}

Цена: 500rsd + <a href="https://t.me/cardak_caja/645?single">чай</a>',
    'admin',
    unixepoch(),
    1
);
COMMIT;
```

Подписи анонсов отправляются с `parse_mode=HTML`, поэтому в шаблоне можно использовать ссылки `<a href="...">текст</a>`. Значения `Place`, `Topics` и `ClubName` экранируются перед подстановкой.

Перед запуском приложение разбирает все активные шаблоны. Ошибка разбора попадает в `error_entry` и журнал событием `template.render_failed`.

## Известные особенности Telegram

Проверка шага 2 выполняется вместе с пользователем: нужен тестовый бот, чат и канал. Пока не заполнено.

Что проверить и что должно быть в журнале:

- [ ] Вступление и выход участника в чате и канале: события `chat_member` дают записи `membership.observed` с `resource=chat` и `resource=channel`.
- [ ] Пользователь есть в списке администраторов: бот открывает меню, а не отвечает `bot.start.not_admin`.
- [ ] Опрос, отправленный в тестовый чат вручную через Bot API, приносит ответ, смену ответа и отзыв голоса. На этапах 4–5 обновления `poll` и `poll_answer` только принимаются и сохраняются в `inbound_update`; обработка появится на этапе 8.

## Production

Production не запускается на этапах 4–5. Файлы подготовлены:

```sh
cp deploy/.env.prod.example deploy/.env.prod
cp deploy/Caddyfile.example deploy/Caddyfile
docker compose -f deploy/docker-compose.prod.yml up -d --build
```

Для запуска нужны домен `misk.club`, сервер, production-бот и доступ к серверу. При `MISK_ENV=production` приложение не стартует без `MISK_ALLOW_PRODUCTION=yes` и `MISK_PUBLIC_URL`.

## Журнал

Журнал — структурированный JSON в stdout, по одной записи на строку, с уровнями `DEBUG`, `INFO`, `ERROR` и позицией в коде. Ошибки дублируются в таблицу `error_entry`. Токен бота и тексты сообщений пользователей в журнал не попадают.

Основные события: `meeting.created`, `meeting.datetime_changed`, `meeting.topic_added`, `meeting.topic_removed`, `meeting.place_changed`, `meeting.poster_replaced`, `meeting.cancelled`, `announcement.published`, `announcement.updated`, `announcement.deleted`, `announcement.restored`, `app.started`, `app.stopped`.

## Тесты

```sh
go vet ./...
go test ./...
```

Покрыто: проверка конфигурации, формат журнала и `request_id`, миграции и триггеры, повторная доставка обновлений, шаблоны и отсутствующие переменные, афиша-заглушка, права администратора, создание и редактирование встреч, отмена, удаление и повторная публикация, сайт, SEO, `robots.txt`, `sitemap.xml`, резервное копирование и восстановление.

## Отклонения от плана

Две мелочи, где план разошёлся с реальностью Go и SQLite:

- В Go нет `utf16.RuneCountInString`; длина подписи считается как `len(utf16.Encode([]rune(text)))`, то есть в единицах UTF-16.
- Триггер `template_version_no_update` запрещает менять содержимое версии, но разрешает менять только `is_active`, иначе шаг 10 («деактивация старой версии») несовместим с триггером из раздела 8.4.
- Для безопасного повтора обработки обновления у встречи есть служебная колонка `origin_update_id` (миграция `00003`). Повторная обработка того же `update_id` находит уже созданную встречу и не создаёт дубликат.

## Диаграммы

Диаграммы в документации описываются текстом Mermaid рядом с правилами, чтобы их было удобно версионировать и менять вместе со сценариями. Для UML use-case диаграммы используется синтаксис Mermaid `usecase-beta` (добавлен в Mermaid 12); поддержка зависит от Markdown-рендерера. Диаграммы последовательностей и состояний также представлены как Mermaid-блоки.
