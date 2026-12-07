# План реализации этапов 4–5: бот и сайт

**Дата:** 7 декабря 2026  
**Статус:** план согласован. Все решения по модулям и правилам приняты планировщиком; исполнитель только выполняет план.  
**Основание:** [сценарии и правила](scenarios-and-rules.md), [модель данных](data-model.md), [технологическая архитектура](technology-research.md).

## 1. Роль исполнителя

- Выполняйте шаги раздела 12 по порядку. После каждого шага запускайте `go vet ./... && go test ./...` и делайте коммит.
- Используйте только модули из раздела 4 и только так, как описано в плане. Модули не заменяются, не добавляются и не расширяются.
- Правила продукта, структура пакетов, формат журнала и тексты шаблонов заданы планом. Не меняйте их и не добавляйте возможностей из раздела 3.
- Перед работой с библиотекой сверяйтесь с её документацией через Context7: `/go-telegram/bot`, `/gitlab_cznic/sqlite`, `/pressly/goose`, `/go-chi/docs`, `/jmoiron/sqlx`, `/masterminds/squirrel`, `/urfave/cli`, `/stretchr/testify`. Подсказки раздела 11 проверены на версиях из раздела 4.
- Если план противоречит реальности, действуйте по разделу 15.
- Токены и файлы с переменными окружения не попадают в Git.

## 2. Результат

После выполнения плана в тестовой среде работает:

- одно приложение `misk` на Go: Telegram-бот на long polling и публичный сайт в одном процессе с одной базой SQLite;
- администратор клуба создаёт встречу в личном диалоге с ботом, и анонс сразу публикуется в канале с афишей-заглушкой;
- администратор меняет дату и время, темы, место и афишу, отменяет встречу, удаляет анонс и публикует его повторно, а публикация в канале обновляется;
- шаблоны, настройки, журнал действий, журнал ошибок и входящие обновления Telegram хранятся в базе;
- сайт показывает ближайшую встречу, архив, страницы встреч и афиши, отдаёт `robots.txt` и `sitemap.xml`;
- журнал приложения всегда выводится структурированным JSON с тремя уровнями;
- приложение собирается в Docker-образ, есть файлы запуска для тестовой и production-сред и команда резервного копирования.

## 3. Объём

**Входит (этап 4):** каркас приложения и база со миграциями; журналирование; хранение шаблонов, настроек и журналов; проверка прав администратора; создание и редактирование встреч; публикация, обновление, удаление и повторная публикация анонсов; афиша-заглушка и замена афиши; отмена встречи; изоляция сред; Docker.

**Входит (этап 5):** страницы сайта, SEO-метаданные из базы, `robots.txt`, `sitemap.xml`, отдача афиш, запрет индексации в тестовой среде, конфигурация запуска.

**Не входит:** заявки и приветствия (этап 6), Mini App (этап 7), опрос «Буду / Не буду», планировщик и послевстречные опросы (этап 8), уведомления администраторов о сбоях, админ-панель, полноценная генерация афиш, аналитика, многоязычность. Публичный запуск на `misk.club` выполняется отдельно вместе с пользователем.

## 4. Модули

Версии проверены на дату плана.

| Модуль | Версия | Назначение в проекте |
|---|---|---|
| Стандартная библиотека Go | 1.27 | Журнал `log/slog`, шаблоны, HTTP-сервер, рисование, переменные окружения |
| `github.com/go-telegram/bot` | v1.31.1 | Telegram Bot API, long polling |
| `modernc.org/sqlite` | v1.64.0 | Драйвер SQLite без CGO |
| `github.com/pressly/goose/v3` | v3.30.2 | Применяет SQL-миграции при старте |
| `golang.org/x/image` | v0.48.0 | Текст на афише-заглушке |
| `github.com/go-chi/chi/v5` | v5.5.0 | Маршрутизация сайта и идентификатор запроса |
| `github.com/jmoiron/sqlx` | v1.4.0 | Чтение строк базы в структуры, транзакции |
| `github.com/Masterminds/squirrel` | v1.5.4 | Построение `INSERT` и `UPDATE` |
| `github.com/urfave/cli/v3` | v3.14.0 | Подкоманды приложения |
| `github.com/stretchr/testify` | v1.12.1 | Утверждения в тестах |
| `github.com/samber/lo` | v1.53.0 | Помощники для срезов — только по правилу ниже |
| `github.com/samber/do/v2` | v2.1.0 | На этапах 4–5 не используется |

Из стандартной библиотеки используются:

- `log/slog`: журнал в формате JSON с исходной позицией;
- `html/template`: страницы сайта; `text/template`: шаблоны из базы;
- `database/sql`: соединение с базой и миграции;
- `net/http`: HTTP-сервер и тесты через `net/http/httptest`;
- `embed`: миграции, HTML-шаблоны и CSS внутри бинарного файла;
- `context`, `os/signal`: корректная остановка;
- `time`, `time/tzdata`: время Белграда без зависимости от файла часовых поясов в контейнере;
- `image`, `image/draw`, `image/png`: афиша-заглушка;
- `slices`, `maps`: операции над срезами и отображениями;
- `io/fs`: чтение встроенных миграций; `unicode/utf16`: подсчёт длины подписи;
- `testing`: тесты.

**Правила для `chi`.** Используются только маршрутизатор (`chi.NewRouter`, `Use`, `Get`, `NotFound`), чтение параметров пути (`chi.URLParam`) и идентификатор запроса (`middleware.RequestID`, `middleware.GetReqID`). Остальные готовые обработчики chi не используются: они пишут журнал вне `slog` или дублируют правила раздела 7.

**Правила для `sqlx` и `squirrel`.** Описаны в разделе 8: все записи идут через двух общих помощников, построенных на `squirrel`, все чтения — через `sqlx`.

**Правила для `samber/lo`.** Сначала стандартная библиотека: `slices`, `maps`, функции `min` и `max`, обычный цикл `for`. Функции `lo` допустимы только из списка `Map`, `Filter`, `FilterMap`, `GroupBy`, `Uniq`, `Compact`, `Partition`, `Keys`, `Values`, и только когда один вызов заменяет цикл. Подпакеты `lo/parallel`, `lo/mutable` и цепочки функций не используются.

**Правила для `samber/do/v2`.** На этапах 4–5 зависимости передаются аргументами конструкторов, контейнер не создаётся. Контейнер вводится позже, только если одну и ту же сборку служб придётся повторить в трёх и более местах. Тогда он разрешён только в `cmd/misk/main.go` через `do.New`, `do.Provide`, `do.Invoke` и `do.ShutdownWithContext`; пакеты `internal/*` его не импортируют.

**Правила для тестов.** Утверждения — только `testify/assert` и `testify/require`: `require` для ошибок, останавливающих тест, `assert` для проверок результата. Случаи с разными входными данными оформляются таблицей: срез структур с полем `name` и вызовом `t.Run` для каждого элемента. Тесты создают службы напрямую с подменным Telegram и не используют контейнер зависимостей.

**Не использовать:** веб-фреймворки (Gin, Echo, Fiber), ORM и построители запросов кроме перечисленных (GORM, sqlc), библиотеки конфигурации (Viper, Cobra, envconfig), библиотеки журналирования (zap, zerolog), библиотеки транслитерации, библиотеки рисования (fogleman/gg, ImageMagick), JavaScript-фреймворки и сборщики клиента. На сайте нет JavaScript.

Для развёртывания используются Docker Compose и Caddy в роли HTTPS-прокси. Это инструменты запуска, а не зависимости приложения.

## 5. Структура репозитория

```
Dockerfile                    сборка образа
cmd/misk/main.go              подкоманды приложения
internal/config/              переменные окружения и их проверка
internal/logx/                журнал в контексте и запись ошибок
internal/store/               SQLite, миграции, все SQL-запросы и типы записей
internal/store/migrations/    SQL-файлы миграций
internal/texts/               шаблоны из базы и их рендеринг
internal/poster/              афиша-заглушка
internal/telegram/            интерфейс отправки и обёртка над go-telegram/bot с проверкой среды
internal/bot/                 приём обновлений, диалоги, права администратора
internal/site/                HTTP-обработчики, HTML-шаблоны, CSS
deploy/                       compose-файлы для тестовой и production-сред, примеры env и Caddyfile
```

Пакетов не добавлять. SQL-код находится только в `internal/store`, обращения к Telegram — только через `internal/telegram`, тексты для пользователя — только из базы через `internal/texts`.

## 6. Конфигурация

Только переменные окружения. Файлы с ними не коммитятся.

| Переменная | Назначение |
|---|---|
| `MISK_ENV` | `test` или `production`, обязательна |
| `MISK_ALLOW_PRODUCTION` | должна быть `yes` при `MISK_ENV=production`, иначе приложение не стартует |
| `TELEGRAM_BOT_TOKEN` | токен бота, обязателен |
| `CLUB_CHAT_ID` | идентификатор чата клуба |
| `CLUB_CHANNEL_ID` | идентификатор канала клуба |
| `MISK_DATA_DIR` | каталог базы, по умолчанию `./data` |
| `MISK_LISTEN_ADDR` | адрес HTTP-сервера, по умолчанию `:8080` |
| `MISK_PUBLIC_URL` | адрес сайта без завершающего слеша, например `https://misk.club`; обязателен в production |
| `MISK_LOG_LEVEL` | `debug`, `info` или `error`; по умолчанию `info`. Другое значение — ошибка запуска |

Идентификаторы чата и канала могут быть пустыми при первом запуске: приложение пишет предупреждение в журнал и не выполняет действия администратора. Бот печатает идентификатор чата в журнал, когда его добавляют в чат или канал (обновление `my_chat_member`). Так пользователь узнаёт идентификаторы и задаёт их.

## 7. Журналирование

### 7.1 Формат

- Журнал — только `log/slog` из стандартной библиотеки. Обработчик один: `slog.NewJSONHandler(os.Stdout, ...)` с `AddSource: true`. Журнал всегда является структурированным JSON, по одной записи на строку.
- Уровень задаёт `MISK_LOG_LEVEL`. Используются только три уровня: `Debug`, `Info`, `Error`. Уровень `Warn` и другие не используются нигде.
- Каждая запись содержит время, уровень, сообщение, `request_id` и позицию в коде: файл и номер строки, откуда записан журнал.

```go
var level slog.Level // значение MISK_LOG_LEVEL
switch strings.ToLower(os.Getenv("MISK_LOG_LEVEL")) {
case "", "info":
	level = slog.LevelInfo
case "debug":
	level = slog.LevelDebug
case "error":
	level = slog.LevelError
default:
	// ошибка запуска
}
slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level, AddSource: true})))
```

- Посторонние выводы в журнал не попадают: обработчики библиотеки Telegram, HTTP-сервер и паники направляются в `slog` по разделу 7.4. Для `http.Server` поле `ErrorLog` получает журнал, который ничего не пишет (`log.New(io.Discard, "", 0)`).

### 7.2 Уровни

| Уровень | Что записывается |
|---|---|
| `Debug` | События, нужные только при отладке. По умолчанию выключены: уровень включается значением `MISK_LOG_LEVEL=debug` на время отладки |
| `Info` | Важное событие бизнес-логики |
| `Error` | Ошибка, требующая срочного вмешательства разработчика |

- В журнал пишется только бизнес-логика: обработчики бота, обработчики страниц сайта и запуск приложения. Пакеты `internal/store`, `internal/texts`, `internal/telegram`, `internal/poster` ошибок в журнал не пишут, а возвращают их.
- Сообщение — имя события в виде `объект.событие` латиницей, например `meeting.created`. Данные передаются атрибутами.
- Токен бота в журнал не попадает никогда. Тексты сообщений пользователей в журнал не записываются.

### 7.3 Идентификатор запроса

- Для HTTP-запроса идентификатор создаёт `middleware.RequestID` из chi; он же возвращается в заголовке ответа `X-Request-Id`.
- Для обновления Telegram идентификатор равен `tg-<update_id>`.
- Журнал с атрибутом `request_id` сохраняется в контексте на входе обработчика. Пакет `internal/logx` состоит из трёх функций:

```go
// With сохраняет журнал запроса в контексте.
func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, key{}, logger)
}

// From возвращает журнал запроса или общий журнал приложения.
func From(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(key{}).(*slog.Logger); ok {
		return logger
	}
	return slog.Default()
}

// Error пишет запись уровня Error; позицией будет строка вызывающего кода.
func Error(ctx context.Context, msg string, attrs ...any) {
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:])
	r := slog.NewRecord(time.Now(), slog.LevelError, msg, pcs[0])
	r.Add(attrs...)
	_ = From(ctx).Handler().Handle(ctx, r)
}
```

`key` — закрытый тип для ключа контекста в этом же пакете.

- События `Info` и `Debug` записываются напрямую: `logx.From(ctx).Info("meeting.created", "meeting_id", id)`. Обёртки вокруг таких вызовов не создаются, иначе в журнале окажется позиция обёртки.

### 7.4 События этапов 4–5

**Info, бизнес-события**

| Событие | Атрибуты |
|---|---|
| `meeting.created` | `meeting_id`, `slug`, `admin_id` |
| `meeting.datetime_changed` | `meeting_id`, `old_starts_at`, `new_starts_at` |
| `meeting.topic_added`, `meeting.topic_removed` | `meeting_id`, `topic_id` |
| `meeting.place_changed`, `meeting.cancelled` | `meeting_id` |
| `meeting.poster_replaced` | `meeting_id`, `poster_id` |
| `announcement.published`, `announcement.updated` | `meeting_id`, `message_id` |
| `announcement.deleted`, `announcement.restored` | `meeting_id` |
| `app.started`, `app.stopped` | `env`, `bot_username`, `listen_addr` |

**Error, требуется вмешательство разработчика**

| Событие | Атрибуты |
|---|---|
| `telegram.request_failed` | `operation`, `error` |
| `telegram.polling_failed` | `error`. Только при отклонённом токене или запрете доступа (`bot.ErrorUnauthorized`, `bot.ErrorForbidden`); остальные ошибки опроса Telegram — уровень `Debug` с сообщением `telegram.polling_retry` |
| `database.request_failed` | `operation`, `error` |
| `template.render_failed` | `template_key`, `error` |
| `environment.guard_rejected` | `chat_id`, `operation` |
| `http.handler_panic` | `error`, `request_id` |
| `update.processing_failed` | `update_id`, `error` |

**Debug**

| Событие | Атрибуты |
|---|---|
| `update.received` | `update_id`, `types` |
| `http.request` | `method`, `path`, `status`, `duration_ms` |
| `telegram.request` | `method`, `payload`. Поступает из отладочного обработчика библиотеки, который подключён через `bot.WithDebugHandler` |

- Каждое событие уровня `Error` одновременно записывается в таблицу `error_entry` функцией `(*store.Store).LogError(ctx, operation, err, details)`, а в журнал передаётся её идентификатор `error_id`. Оба действия выполняет одна функция `logx.Fail(ctx, store, operation, err, attrs...)`: она вызывает `LogError` и затем `logx.Error`. Бизнес-код использует только `logx.Fail`. Единственное исключение — ошибка запуска в `main`, где база ещё недоступна: там вызывается `logx.Error`.
- Для обработчиков библиотеки без контекста (`bot.WithErrorsHandler`) используется `context.Background()`.
- Неверный ввод администратора, например неразобранная дата, ошибкой не является и в журнал не пишется.

## 8. База данных

### 8.1 Подключение

- Имя драйвера — `sqlite`. Строка подключения: `file:<каталог>/misk.db?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=1&_txlock=immediate`.
- База открывается через `database/sql`, затем `db.SetMaxOpenConns(1)`: запросы приложения выполняются по очереди и не спорят за файл базы.
- Миграции применяются к этому же `*sql.DB`, после чего он обёртывается функцией `sqlx.NewDb(db, "sqlite")`. Всё приложение работает с `*sqlx.DB`.
- Внутри транзакции все запросы выполняются через `*sqlx.Tx`, а не через `*sqlx.DB`, иначе приложение повиснет в ожидании единственного соединения. Транзакция открывается через `db.BeginTxx(ctx, nil)`, после чего сразу следует `defer tx.Rollback()`: это безопасно и после фиксации.
- Моменты времени хранятся в секундах Unix. Идентификаторы Telegram — `int64`.

### 8.2 Миграции

Миграции — SQL-файлы `internal/store/migrations/00001_name.sql`, применяются при старте до всех остальных действий:

```go
//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrate(ctx context.Context, db *sql.DB) error {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
```

Каждый файл содержит обязательные маркеры, без них goose не применит миграцию:

```sql
-- +goose Up
-- SQL для применения
-- +goose Down
-- SQL для отмены
```

В дальнейшем каждое изменение схемы — новый файл. Существующие файлы не редактируются.

### 8.3 Доступ к данным

Цель правила — не повторять одинаковый SQL. Проверенный образец помощников:

```go
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// insertRow вставляет строку и возвращает идентификатор.
func insertRow(ctx context.Context, db execer, table string, row map[string]any) (int64, error) {
	query, args, err := squirrel.Insert(table).SetMap(row).PlaceholderFormat(squirrel.Question).ToSql()
	if err != nil {
		return 0, err
	}
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// updateRow изменяет строку с заданным идентификатором.
func updateRow(ctx context.Context, db execer, table string, id int64, changes map[string]any) error {
	query, args, err := squirrel.Update(table).SetMap(changes).Where(squirrel.Eq{"id": id}).PlaceholderFormat(squirrel.Question).ToSql()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, query, args...)
	return err
}
```

- Все `INSERT` и `UPDATE` строятся только через `insertRow` и `updateRow` на `squirrel`. Строки с текстом `INSERT` или `UPDATE` в коде не встречаются.
- Исключение одно: таблицы `inbound_update` и `dialog_state`, у которых ключ не `id`. Для них в `internal/store` есть собственные функции `acceptUpdate` и `saveDialog`; `acceptUpdate` игнорирует повторную вставку и возвращает признак «обновление новое» по числу затронутых строк.
- Всегда указывается `PlaceholderFormat(squirrel.Question)`: без него `squirrel` формирует заполнители для PostgreSQL.
- Все чтения выполняются через `sqlx`: `GetContext` для одной строки и `SelectContext` для списка, в структуры с тегами `db`. Запись `SELECT *` не используется: список столбцов каждой таблицы задан константой вроде `meetingCols` и повторно используется во всех запросах этой таблицы.
- `insertRow` и `updateRow` принимают и `*sqlx.DB`, и `*sqlx.Tx`, поэтому одни и те же функции работы с данными работают внутри транзакции и вне её.
- Поля, изменённые действием администратора, передаются в `updateRow` одним словарём.

### 8.4 Таблицы миграции `00001_init`

| Таблица | Основные поля и ограничения |
|---|---|
| `club_user` | `tg_id` (первичный ключ), `username`, `first_name`, `last_name`, `seen_at` |
| `membership_observation` | `id`, `user_id`, `resource` (`chat` или `channel`), `state` (`member` или `left`), `source` (`event` или `lookup`), `observed_at` |
| `meeting` | `id`, `slug` (уникален), `starts_at`, `local_date`, `local_time`, `tz`, `place`, `status` (`scheduled` или `cancelled`), `source` (`created` или `manual`), `created_at`, `updated_at` |
| `meeting_topic` | `id`, `meeting_id`, `position`, `text`, `deleted_at` (пустой, пока тема активна) |
| `poster_asset` | `id`, `meeting_id`, `source` (`placeholder` или `uploaded`), `mime_type`, `data` (BLOB), `tg_file_id`, `is_current`, `created_at`; у встречи одна текущая афиша |
| `channel_publication` | `id`, `meeting_id` (уникален), `tg_chat_id`, `tg_message_id`, `state` (`active` или `deleted`), `template_key`, `template_version_id`, `caption`, `poster_id`, `published_at`, `updated_at`, `deleted_at` |
| `template` | `key` (первичный ключ), `allowed_vars` (JSON), `description` |
| `template_version` | `id`, `template_key`, `version`, `text`, `author`, `created_at`, `is_active`; уникальна пара «ключ, версия», активная версия у ключа ровно одна |
| `setting`, `setting_revision` | текущие значения и история правок с автором и временем |
| `audit_entry` | `id`, `at`, `action`, `entity_type`, `entity_id`, `actor_type`, `actor_tg_id`, `actor_name`, `details` (JSON) |
| `error_entry` | `id`, `at`, `operation`, `message`, `context` (JSON) |
| `inbound_update` | `update_id` (первичный ключ), `received_at`, `type`, `payload` (JSON), `status` (`new`, `done` или `failed`), `attempts`, `error_id` |
| `dialog_state` | `user_tg_id` (первичный ключ), `flow`, `meeting_id`, `updated_at` |

Таблицы отметок участия, заявок и опросов на этих этапах не создаются: они добавятся миграциями этапов 6–8.

Триггеры в миграции: запрет `UPDATE` и `DELETE` для `audit_entry` и `template_version`; запрет `DELETE` для `error_entry`, `inbound_update`, `membership_observation`.

### 8.5 Начальные данные миграции `00002_seed`

Настройки: `club.name` («Институт Мискатоник»), `meeting.default_time` («19:00»), `site.channel_link` (пустая).

Шаблоны создаются с автором `system` и активной версией 1. Переменные записываются в синтаксисе Go: `{{.Date}}`. При рендеринге передаются только перечисленные переменные, каждая обязательно присутствует, даже пустой строкой:

- `Name` — имя администратора;
- `Date` («12 декабря 2026»), `Weekday` («суббота»), `Time` («19:00»);
- `Place` — место; `Topics` — пронумерованный список тем или пустая строка; `TopicsShort` — темы через запятую или «темы уточняются»;
- `ClubName`, `DefaultTime`, `Status`, `Publication`.

**Шаблоны бота**

| Ключ | Текст |
|---|---|
| `bot.start.admin` | Здравствуйте, {{.Name}}! Вы вошли как администратор клуба. Выберите действие в меню. |
| `bot.start.not_admin` | Этот бот предназначен для администраторов клуба. |
| `bot.menu.new_meeting` | Новая встреча |
| `bot.menu.next_meeting` | Ближайшая встреча |
| `bot.btn.edit_datetime` | Изменить дату и время |
| `bot.btn.add_topic` | Добавить тему |
| `bot.btn.del_topic` | Удалить тему |
| `bot.btn.edit_place` | Изменить место |
| `bot.btn.replace_poster` | Заменить афишу |
| `bot.btn.sync` | Обновить публикацию |
| `bot.btn.cancel_meeting` | Отменить встречу |
| `bot.btn.delete_announcement` | Удалить анонс |
| `bot.btn.publish_announcement` | Опубликовать анонс |
| `bot.btn.back` | Назад |
| `bot.btn.yes` | Да |
| `bot.btn.no` | Нет |
| `bot.btn.cancel` | Отмена |
| `bot.meeting.ask_datetime` | Отправьте дату встречи в формате ДД.ММ.ГГГГ. Можно указать время через пробел: ДД.ММ.ГГГГ ЧЧ:ММ. Без времени встреча начнётся в {{.DefaultTime}}. |
| `bot.meeting.invalid_datetime` | Не удалось разобрать дату. Отправьте дату в формате ДД.ММ.ГГГГ или ДД.ММ.ГГГГ ЧЧ:ММ. Дата должна быть сегодня или позже. |
| `bot.meeting.card` | {{.Status}}. Дата: {{.Weekday}}, {{.Date}}. Время: {{.Time}}. Место: {{.Place}}. Публикация: {{.Publication}}. Темы: {{.Topics}}. |
| `bot.meeting.ask_topic` | Отправьте текст новой темы одним сообщением. |
| `bot.meeting.ask_place` | Отправьте место встречи одним сообщением. |
| `bot.meeting.ask_poster` | Отправьте новое изображение афиши одним фото. |
| `bot.meeting.no_topics` | У встречи пока нет тем. |
| `bot.meeting.published` | Анонс опубликован в канале. |
| `bot.meeting.cancelled` | Встреча отменена. Анонс в канале заменён сообщением об отмене. |
| `bot.meeting.announcement_deleted` | Анонс удалён из канала. Встреча сохранена и скрыта с сайта. |
| `bot.meeting.announcement_restored` | Анонс снова опубликован в канале. |
| `bot.meeting.not_found` | Предстоящих встреч нет. Создайте новую встречу. |
| `bot.meeting.cancel_ask` | Отменить встречу {{.Date}}? Подписчики канала увидят сообщение об отмене. |
| `bot.meeting.delete_ask` | Удалить анонс из канала? Встреча сохранится, но будет скрыта с сайта. |
| `bot.meeting.too_long` | Изменение не сохранено: текст анонса получается длиннее 1024 символов. Сократите темы или место. |
| `bot.common.cancelled` | Действие отменено. |
| `bot.common.error` | Не удалось выполнить действие. Ошибка записана в журнал. |

Для карточки встречи код подставляет `Place` = «не указано», если место пусто, `Topics` = «темы уточняются», если тем нет, и `Publication` = «нет», если публикации нет.

**Шаблоны канала.** Многострочные тексты; `\n` в таблице обозначает перевод строки.

| Ключ | Текст |
|---|---|
| `announcement` | {{.ClubName}} приглашает на встречу клуба\n\n{{.Weekday}}, {{.Date}}, в {{.Time}}\n{{if .Place}}Место: {{.Place}}\n{{end}}\nТемы:\n{{if .Topics}}{{.Topics}}{{else}}Темы уточняются{{end}} |
| `announcement.cancelled` | Встреча {{.Date}} отменена.\n\nО новой дате мы сообщим в этом канале. |

**Шаблоны сайта**

| Ключ | Текст |
|---|---|
| `site.home.title` | Институт Мискатоник — книжный и дискуссионный клуб в Белграде |
| `site.home.description` | Расписание встреч русскоязычного книжного и дискуссионного клуба Институт Мискатоник в Белграде: темы, время, место и архив прошлых встреч. |
| `site.home.intro` | Русскоязычный книжный и дискуссионный клуб в Белграде. |
| `site.next_heading` | Ближайшая встреча |
| `site.archive_heading` | Архив встреч |
| `site.time_heading` | Когда |
| `site.place_heading` | Место |
| `site.topics_heading` | Темы |
| `site.status.cancelled` | Встреча отменена |
| `site.status.past` | Встреча прошла |
| `site.empty` | Предстоящих встреч пока нет. |
| `site.bot_link_text` | Telegram-бот клуба |
| `site.channel_link_text` | Канал клуба |
| `site.meta.home.title` | Институт Мискатоник — книжный и дискуссионный клуб в Белграде |
| `site.meta.home.description` | Расписание встреч русскоязычного книжного и дискуссионного клуба Институт Мискатоник в Белграде: темы, время, место и архив прошлых встреч. |
| `site.meta.meeting.title` | Встреча {{.Date}} — Институт Мискатоник |
| `site.meta.meeting.description` | Встреча клуба Институт Мискатоник: {{.Weekday}}, {{.Date}}, в {{.Time}}. Темы: {{.TopicsShort}}. |

## 9. Поведение бота

### 9.1 Приём обновлений

- Бот создаётся с опциями `WithAllowedUpdates` (перечень в разделе 11), `WithNotAsyncHandlers`, `WithWorkers(1)`, `WithErrorsHandler`, `WithDefaultHandler` и `WithDebugHandler`. Обработчики выполняются по очереди: один за другим.
- Регистрируется один обработчик через `RegisterHandlerMatchFunc`, который принимает обновления с `Message`, `CallbackQuery` или `ChatMember`. Обновления остальных типов передаются обработчику по умолчанию.
- На входе обработчик записывает событие `update.received` уровня `Debug` и сохраняет обновление в `inbound_update` через `acceptUpdate`. Если обновление уже записано, оно пропускается. После обработки запись получает статус `done`; при панике или ошибке — `failed` и ссылку на запись журнала ошибок.
- При старте записи в статусе `new` или `failed` обрабатываются заново.
- Обновления `chat_member` сохраняются как наблюдение членства: статусы `left` и `kicked` означают «не состоит», остальные — «состоит».
- Обрабатываются только личные диалоги (`message.chat.type` равно `private`). Сообщения из чатов и каналов игнорируются.

### 9.2 Права администратора

- Перед каждым действием администратора приложение проверяет, входит ли пользователь в список администраторов чата или канала. Список получается методом `getChatAdministrators` для обоих ресурсов и хранится в памяти 5 минут.
- Ошибкой считается и отказ Telegram: в этом случае действие не выполняется, пользователь получает `bot.common.error`, а ошибка попадает в журнал.
- Кто не администратор, получает `bot.start.not_admin` и ничего больше сделать не может.

### 9.3 Диалог

Состояние диалога хранится в `dialog_state`. Ввод текста «Отмена» или команда `/start` сбрасывают состояние.

Главное меню — клавиатура с кнопками «Новая встреча» и «Ближайшая встреча». Вторая кнопка открывает меню ближайшей предстоящей встречи, а если предстоящих встреч несколько, сначала показывает их список.

| Сценарий `flow` | Шаг `step` | Что вводит администратор | Результат |
|---|---|---|---|
| `new_meeting` | `datetime` | `ДД.ММ.ГГГГ` или `ДД.ММ.ГГГГ ЧЧ:ММ` | встреча создана, анонс опубликован, открыто меню встречи |
| `meeting` | `datetime` | то же | изменены дата и время |
| `meeting` | `topic` | текст темы | тема добавлена |
| `meeting` | `place` | текст места | изменено место |
| `meeting` | `poster` | фотография | афиша заменена |

- Дата разбирается функцией `time.ParseInLocation` с часовым поясом `Europe/Belgrade`. Прошедшая дата не принимается. Если время не указано, берётся настройка `meeting.default_time`.
- Меню встречи — сообщение с карточкой и инлайн-клавиатурой: изменить дату и время, добавить тему, удалить тему, изменить место, заменить афишу, обновить публикацию, отменить встречу, удалить анонс, назад. Удаление темы показывает список тем кнопками.
- Данные кнопки — строки с префиксом до двоеточия, например `mtg:topic`. Общая длина не превышает 64 байта. На каждое нажатие вызывается `answerCallbackQuery`.
- Менять можно только предстоящие встречи со статусом `scheduled`.

### 9.4 Встреча и публикация в канале

- **Адрес страницы встречи** (`slug`) — дата создания в формате `ГГГГ-ММ-ДД`. Если такой адрес занят, добавляется суффикс `-2`, `-3` и так далее. После создания адрес не меняется.
- **Создание.** Приложение рисует афишу-заглушку, сохраняет встречу и афишу в одной транзакции, отправляет в канал фото с подписью по шаблону `announcement` и сохраняет идентификатор сообщения в `channel_publication`. Если отправка не удалась, встреча остаётся без публикации, а в меню встречи есть кнопка публикации.
- **Любое изменение.** Сначала проверяется результат: подпись по шаблону не длиннее 1024 единиц UTF-16 (`unicode/utf16.RuneCountInString`). Затем изменение и запись журнала сохраняются одной транзакцией, после чего вызывается синхронизация публикации.
- **Синхронизация публикации** — одна функция для всех случаев. Если подпись или афиша изменились, она вызывает `editMessageCaption` или `editMessageMedia` и обновляет снимок публикации. Кнопка «Обновить публикацию» вызывает ту же функцию и исправляет расхождение с каналом после сбоя.
- **Отмена встречи.** После подтверждения встреча получает статус `cancelled`, а подпись публикации заменяется на шаблон `announcement.cancelled`.
- **Удаление анонса.** После подтверждения сообщение удаляется из канала, публикация получает статус `deleted`. В меню появляется кнопка повторной публикации.
- **Повторная публикация** отправляет фото с сохранённой афишей и подпись заново и создаёт новую активную публикацию.
- **Замена афиши.** Из присланной фотографии берётся размер с наибольшим разрешением, файл скачивается через `getFile` и сохраняется новой афишей; предыдущая остаётся в истории.
- Повторное нажатие кнопки не создаёт второй публикации и не дублирует действие: каждое действие сначала проверяет текущее состояние.

Каждое действие администратора записывается в `audit_entry` внутри той же транзакции. Запись содержит ключ и версию шаблона и готовый текст, если сообщение отправлено по шаблону.

## 10. Сайт

| Маршрут | Страница |
|---|---|
| `GET /` | ближайшая встреча, архив, ссылка на бота и на канал |
| `GET /meetings/{slug}` | страница встречи |
| `GET /media/posters/{id}` | изображение афиши |
| `GET /robots.txt`, `GET /sitemap.xml` | правила для поисковиков |
| `GET /healthz` | `200`, если база отвечает |
| остальные адреса | страница 404 |

- **Маршрутизация.** Роутер chi: `r.Use(middleware.RequestID)`, затем собственный обработчик из раздела 7.3 и обработчик восстановления после паники, затем маршруты `r.Get`. Параметр пути читается через `chi.URLParam`. Для остальных адресов зарегистрирован `r.NotFound`.
- **Видимость встречи.** Встреча показывается, если у неё есть активная публикация или источник записи `manual`. Ближайшая — предстоящая встреча со статусом `scheduled` с наименьшим временем начала. Архив — остальные видимые встречи, включая отменённые, от новых к старым.
- Встреча считается прошедшей, когда наступило время её начала.
- **Страница.** HTML формируется на сервере через `html/template`. Данные встречи: афиша, дата, день недели, время, темы, место; для отменённой встречи — статус из шаблона. Время выводится в поясе Белграда в теге `<time>` с атрибутом `datetime`. Названия месяцев и дни недели записываются в коде массивами.
- **Оформление.** Одна колонка шириной до 720 пикселей по центру страницы, шрифты операционной системы, внешние шрифты не подключаются. Афиша показывается в ширину колонки. Пункт архива — дата и темы в одну строку со ссылкой на страницу встречи.
- **Афиши.** Изображение отдаётся из базы с заголовком `Cache-Control: public, max-age=31536000, immutable`, потому что афиша с данным идентификатором не меняется.
- **SEO.** Заголовок и описание каждой страницы берутся из шаблонов `site.meta.*`. На каждой странице есть канонический адрес на основе `MISK_PUBLIC_URL` и теги Open Graph (`og:title`, `og:description`, `og:image`, `og:url`). Атрибут `lang` равен `ru`. На главной странице и на странице предстоящей встречи добавляется разметка JSON-LD типа `Event` с датой, местом и статусом.
- **Тестовая среда.** Все HTML-ответы содержат заголовок `X-Robots-Tag: noindex`, а `robots.txt` содержит `Disallow: /`. В production индексация разрешена, `sitemap.xml` перечисляет главную страницу и видимые встречи.
- Ссылка на бота собирается из имени бота, полученного через `getMe` при старте.
- Сервер — `http.Server` с таймаутами чтения и записи. Собственный обработчик восстановления после паники отвечает 500 и записывает событие `http.handler_panic`.

## 11. Подсказки по API

### 11.1 `github.com/go-telegram/bot` v1.31.1

- Создание и запуск: `bot.New(token, опции...)`, затем `b.Start(ctx)` в отдельной горутине. Отмена `ctx` останавливает бот после завершения текущих обработчиков.
- Подписка на обновления: `bot.WithAllowedUpdates(bot.AllowedUpdates{bot.AllowedUpdateMessage, bot.AllowedUpdateCallbackQuery, bot.AllowedUpdateChatMember, bot.AllowedUpdateMyChatMember, bot.AllowedUpdatePoll, bot.AllowedUpdatePollAnswer})`. Обновления опросов обрабатываются только на этапе 8; здесь они нужны для проверки в шаге 2.
- Обработчик: `b.RegisterHandlerMatchFunc(func(u *models.Update) bool { ... }, func(ctx context.Context, b *bot.Bot, u *models.Update) { ... })`.
- Имя бота: `b.GetMe(ctx)` возвращает `*models.BotFullInfo`, поле `Username`.
- Список администраторов: `b.GetChatAdministrators(ctx, &bot.GetChatAdministratorsParams{ChatID: id})` возвращает `[]models.ChatMember`. Пользователь — администратор, если `Type` равен `models.ChatMemberTypeOwner` или `models.ChatMemberTypeAdministrator`; его идентификатор — `Owner.User.ID` или `Administrator.User.ID`.
- Клавиатуры передаются в поле `ReplyMarkup`: `models.ReplyKeyboardMarkup{Keyboard: [][]models.KeyboardButton{{{Text: "..."}}}, ResizeKeyboard: true}` или `models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{{Text: "...", CallbackData: "mtg:..."}}}}`.
- Отправка и редактирование: `SendMessage`, `SendPhoto`, `EditMessageText`, `EditMessageCaption`, `EditMessageMedia`, `DeleteMessage`, `AnswerCallbackQuery`.
- Загрузка афиши: `Photo: &models.InputFileUpload{Filename: "poster.png", Data: bytes.NewReader(png)}`. Замена афиши в публикации: `Media: &models.InputMediaPhoto{Media: fileID}`.
- Скачивание файла: `GetFile`, затем адрес из `b.FileDownloadLink(file)`.
- Имена полей параметров уточняйте в файле `methods_params.go` библиотеки той же версии.

### 11.2 `github.com/go-chi/chi/v5` v5.5.0

- Роутер: `r := chi.NewRouter()`, `r.Use(middleware.RequestID)`, `r.Get("/meetings/{slug}", h)`, `r.NotFound(h)`.
- Параметр пути: `chi.URLParam(r, "slug")`. Идентификатор запроса: `middleware.GetReqID(r.Context())`.

### 11.3 `github.com/urfave/cli/v3` v3.14.0

```go
func main() {
	cmd := &cli.Command{
		Name:  "misk",
		Usage: "Институт Мискатоник: бот и сайт",
		Action: runServe, // выполняется без аргументов
		Commands: []*cli.Command{
			{Name: "serve", Usage: "запустить бота и сайт", Action: runServe},
			{Name: "backup", Usage: "создать резервную копию базы", ArgsUsage: "<файл>", Action: runBackup},
			{Name: "healthcheck", Usage: "проверить, что приложение отвечает", Action: runHealthcheck},
		},
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		logx.Error(context.Background(), "app.failed", "error", err)
		os.Exit(1)
	}
}
```

- Действие подкоманды имеет сигнатуру `func(ctx context.Context, cmd *cli.Command) error`. Путь файла читается как `cmd.Args().First()`.

### 11.4 `sqlx` и `squirrel`

- Обёртка базы: `sqlx.NewDb(db, "sqlite")`. Чтение: `db.GetContext(ctx, &m, "SELECT "+meetingCols+" FROM meeting WHERE id = ?", id)` и `db.SelectContext(ctx, &list, ...)`.
- Транзакция: `db.BeginTxx(ctx, nil)`.
- Построение запросов — через помощники `insertRow` и `updateRow` из раздела 8.3.

## 12. Шаги работы

### Шаг 1. Каркас приложения

- `go mod init misk-club-bot`, Go 1.27, зависимости из раздела 4.
- Команды приложения на `urfave/cli` по разделу 11.3: `serve`, `backup <файл>`, `healthcheck`. Команда `backup` выполняет `VACUUM INTO` с путём без кавычек. Команда `healthcheck` запрашивает `/healthz` и завершается с кодом 1 при сбое.
- `internal/config`, журнал по разделу 7, пакет `internal/logx`.
- Подключение базы, миграции и обёртка `sqlx` по разделу 8.
- HTTP-сервер с роутером chi и маршрутом `/healthz`.
- Бот с подпиской из раздела 11.1; обработчики по умолчанию, отладочный обработчик и обработчик ошибок направляют вывод в `slog` по разделу 7.
- Корректная остановка по `SIGINT` и `SIGTERM`.
- Проверка среды: обёртка в `internal/telegram` разрешает отправку только в чат клуба, канал клуба и личные диалоги. Остальные отправки отклоняются с записью `environment.guard_rejected`.
- Связывание служб в `cmd/misk/main.go` явным конструированием.
- `Dockerfile` с двумя стадиями: сборка `golang:1.27-alpine` с `CGO_ENABLED=0`, образ `gcr.io/distroless/static-debian12:nonroot`, том `/data`. Файлы `deploy/docker-compose.test.yml`, `deploy/docker-compose.prod.yml`, `deploy/.env.example`, `deploy/Caddyfile.example`, `.dockerignore`, `.gitignore`.

**Готово, когда:** образ собирается и запускается compose-файлом тестовой среды, `/healthz` отвечает 200, в журнале JSON видны имя бота и событие `app.started`, запуск с `MISK_ENV=production` без `MISK_ALLOW_PRODUCTION=yes` завершается ошибкой, запуск с неверным `MISK_LOG_LEVEL` завершается ошибкой. Тесты покрывают проверку конфигурации, проверку среды и формат журнала: JSON, три уровня, наличие `request_id` и позиции в коде.

### Шаг 2. Проверка допущений Telegram в тестовой среде

Выполняется вместе с пользователем (раздел 13). Результаты записываются в раздел «Известные особенности Telegram» файла `README.md`.

**Готово, когда:** в журнале видны события вступления и выхода для чата и для канала; пользователь есть в списке администраторов; на опрос, отправленный в тестовый чат вручную через Bot API, приходят ответы, смена ответа и отзыв голоса.

### Шаг 3. Шаблоны, настройки, журнал, входящие обновления

- Миграции `00001_init` и `00002_seed` с текстами из раздела 8.5.
- `internal/texts`: функция получает активную версию шаблона, разбирает его как `text/template` с параметром `missingkey=error` и подставляет переменные. Отсутствующая переменная — ошибка. При старте все активные шаблоны проверяются, и ошибки разбора записываются через `logx.Fail`.
- Помощники `insertRow`, `updateRow`, `acceptUpdate`, `saveDialog` по разделу 8.3.
- Запись журнала действий `audit_entry` выполняется только внутри транзакции действия.
- Журнал ошибок и обработка `inbound_update` по разделам 7.4 и 9.1.

**Готово, когда:** тесты показывают, что шаблон с отсутствующей переменной даёт ошибку, все шаблоны из начальных данных разбираются, триггер запрещает изменять журнал, повторный идентификатор обновления обрабатывается один раз, необработанное обновление обрабатывается после перезапуска.

### Шаг 4. Афиша-заглушка

`internal/poster` создаёт PNG 1000×1000: чёрный фон, по центру две строки белым моноширинным шрифтом — название клуба и время встречи. Проверенный образец:

```go
func Placeholder(clubName, clock string) ([]byte, error) {
	const size = 1000
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)

	ft, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: 44, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	d := &font.Drawer{Dst: img, Src: image.NewUniform(color.White), Face: face}

	lines := []string{clubName, clock}
	lineHeight := face.Metrics().Height.Ceil() * 3 / 2
	y := size/2 - (len(lines)-1)*lineHeight/2
	for _, line := range lines {
		x := (size - d.MeasureString(line).Ceil()) / 2
		d.Dot = fixed.P(x, y+face.Metrics().Ascent.Ceil())
		d.DrawString(line)
		y += lineHeight
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
```

Импорты: `bytes`, `image`, `image/color`, `image/draw`, `image/png`, `golang.org/x/image/font`, `golang.org/x/image/font/gofont/gomono`, `golang.org/x/image/font/opentype`, `golang.org/x/image/math/fixed`.

**Готово, когда:** тест декодирует PNG, проверяет размер 1000×1000, чёрный угол и наличие белых пикселей.

### Шаг 5. Диалог и права администратора

Главное меню, `/start`, проверка прав с кэшем, сохранение состояния диалога, сброс командой «Отмена».

**Готово, когда:** в тестах не администратор получает отказ, администратор видит меню, состояние диалога сохраняется между сообщениями.

### Шаг 6. Создание встречи и публикация анонса

Диалог по разделам 9.3 и 9.4: ввод даты и времени, создание встречи, отправка анонса в канал, сохранение публикации, меню встречи.

**Готово, когда:** в тестах с подменным Telegram создание встречи вызывает одну отправку фото в канал с подписью из шаблона, прошедшая дата отклоняется, неверно введённая дата не создаёт встречу.

### Шаг 7. Редактирование встречи

Изменение даты и времени, добавление и удаление тем, изменение места, замена афиши, синхронизация публикации, кнопка «Обновить публикацию».

**Готово, когда:** в тестах каждое изменение обновляет публикацию ровно одним вызовом, изменение с подписью длиннее 1024 единиц не сохраняется, адрес страницы не меняется после переноса даты.

### Шаг 8. Отмена, удаление анонса, повторная публикация

**Готово, когда:** в тестах отмена заменяет подпись публикации, удаление вызывает удаление сообщения, повторная публикация отправляет новое сообщение, повторное нажатие не дублирует действие.

### Шаг 9. Сайт

Страницы и маршруты по разделу 10, HTML-шаблоны и CSS в `internal/site`, SEO-метаданные из базы.

**Готово, когда:** в тестах главная страница показывает предстоящую встречу, неизвестный адрес даёт 404, афиша отдаётся с правильным типом содержимого, встреча без публикации не показана, в тестовой среде есть `X-Robots-Tag: noindex`, `sitemap.xml` содержит только видимые встречи, ответ содержит заголовок `X-Request-Id`.

### Шаг 10. Резервное копирование и документация

- Проверка восстановления в тестовой среде: остановить приложение, подменить файл базы копией, запустить, убедиться, что данные на месте. Способ записывается в `README.md`.
- `README.md` дополняется разделами: запуск тестовой среды, ввод архивной встречи (SQL-вставка со временем начала в прошлом и источником `manual`), правка шаблона (деактивация старой версии и вставка новой с автором и временем), резервное копирование, известные особенности Telegram.

**Готово, когда:** восстановление из копии проверено, разделы README написаны.

### Шаг 11. Подготовка production-конфигурации

Файлы и инструкция запуска готовятся, но production не запускается. Запуск выполняется вместе с пользователем после приёмки.

## 13. Ручные шаги пользователя

Для шага 2:

1. Создать тестового бота в `@BotFather` и получить токен.
2. Создать тестовый чат (супергруппу) и тестовый канал.
3. Добавить бота администратором в чат и в канал; в канале дать право публиковать сообщения.
4. Заполнить переменные окружения по `deploy/.env.example`, взять идентификаторы чата и канала из журнала после добавления бота.
5. По просьбе исполнителя вступить в чат, выйти из чата, вступить в канал, выйти из канала.
6. По просьбе исполнителя ответить на тестовый опрос, изменить ответ и отозвать голос.

Для запуска production: домен `misk.club`, сервер, production-бот, доступ к серверу.

## 14. Приёмка

Бот, тестовая среда:

- [ ] Администратор создаёт встречу, в канале появляется анонс с афишей-заглушкой и подписью.
- [ ] Изменение даты, времени, тем и места обновляет анонс.
- [ ] Присланная фотография заменяет афишу в анонсе.
- [ ] Отмена встречи заменяет анонс сообщением об отмене.
- [ ] Удаление анонса удаляет сообщение, повторная публикация создаёт его заново.
- [ ] Не администратор получает отказ.
- [ ] В журнале базы есть записи всех действий, у каждой указан инициатор.

Сайт, тестовая среда:

- [ ] Главная страница показывает ближайшую встречу и архив.
- [ ] Страницы встреч и афиш открываются, неизвестный адрес даёт 404.
- [ ] Встреча без публикации не показана.
- [ ] Заголовок, описание и канонический адрес соответствуют странице.
- [ ] Индексация запрещена.

Эксплуатация:

- [ ] Журнал содержит только JSON с уровнями `DEBUG`, `INFO` и `ERROR`; в каждой записи есть позиция в коде.
- [ ] Образ собирается, приложение запускается compose-файлом.
- [ ] Резервная копия создаётся командой и восстанавливается.
- [ ] `go vet ./...` и `go test ./...` проходят.

## 15. Если план не сходится с реальностью

Остановитесь и передайте пользователю краткий отчёт: что именно не совпало (файл, строка плана, сообщение об ошибке), что уже сделано и в каком состоянии репозиторий. До ответа не продолжайте.

Поводы остановиться:

- вызов библиотеки на указанной версии работает иначе, чем описано в разделе 11, и документация не помогает;
- Telegram в тестовой среде ведёт себя иначе, чем ожидает шаг 2;
- правило продукта из документации противоречит плану;
- любое действие в production или на реальном сервере.

Замены модулей, новые зависимости и изменения правил плана исполнитель не выполняет.
