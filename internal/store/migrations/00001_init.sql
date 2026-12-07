-- +goose Up
CREATE TABLE club_user (
    tg_id      INTEGER PRIMARY KEY,
    username   TEXT NOT NULL DEFAULT '',
    first_name TEXT NOT NULL DEFAULT '',
    last_name  TEXT NOT NULL DEFAULT '',
    seen_at    INTEGER NOT NULL
);

CREATE TABLE membership_observation (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES club_user(tg_id),
    resource    TEXT NOT NULL CHECK (resource IN ('chat', 'channel')),
    state       TEXT NOT NULL CHECK (state IN ('member', 'left')),
    source      TEXT NOT NULL CHECK (source IN ('event', 'lookup')),
    observed_at INTEGER NOT NULL
);

CREATE TABLE meeting (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    slug       TEXT NOT NULL UNIQUE,
    starts_at  INTEGER NOT NULL,
    local_date TEXT NOT NULL,
    local_time TEXT NOT NULL,
    tz         TEXT NOT NULL,
    place      TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL CHECK (status IN ('scheduled', 'cancelled')),
    source     TEXT NOT NULL CHECK (source IN ('created', 'manual')),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE meeting_topic (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id INTEGER NOT NULL REFERENCES meeting(id),
    position   INTEGER NOT NULL,
    text       TEXT NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE poster_asset (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id  INTEGER NOT NULL REFERENCES meeting(id),
    source      TEXT NOT NULL CHECK (source IN ('placeholder', 'uploaded')),
    mime_type   TEXT NOT NULL,
    data        BLOB NOT NULL,
    tg_file_id  TEXT NOT NULL DEFAULT '',
    is_current  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX poster_asset_current ON poster_asset(meeting_id) WHERE is_current = 1;

CREATE TABLE template (
    key          TEXT PRIMARY KEY,
    allowed_vars TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE template_version (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    template_key TEXT NOT NULL REFERENCES template(key),
    version      INTEGER NOT NULL,
    text         TEXT NOT NULL,
    author       TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    is_active    INTEGER NOT NULL DEFAULT 0,
    UNIQUE (template_key, version)
);

CREATE UNIQUE INDEX template_version_active ON template_version(template_key) WHERE is_active = 1;

CREATE TABLE channel_publication (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id          INTEGER NOT NULL UNIQUE REFERENCES meeting(id),
    tg_chat_id          INTEGER NOT NULL,
    tg_message_id       INTEGER NOT NULL,
    state               TEXT NOT NULL CHECK (state IN ('active', 'deleted')),
    template_key        TEXT NOT NULL,
    template_version_id INTEGER NOT NULL REFERENCES template_version(id),
    caption             TEXT NOT NULL,
    poster_id           INTEGER NOT NULL REFERENCES poster_asset(id),
    published_at        INTEGER NOT NULL,
    updated_at          INTEGER NOT NULL,
    deleted_at          INTEGER
);

CREATE TABLE setting (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE setting_revision (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    setting_key TEXT NOT NULL REFERENCES setting(key),
    value       TEXT NOT NULL,
    author      TEXT NOT NULL,
    created_at  INTEGER NOT NULL
);

CREATE TABLE audit_entry (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    at          INTEGER NOT NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   INTEGER NOT NULL,
    actor_type  TEXT NOT NULL,
    actor_tg_id INTEGER NOT NULL,
    actor_name  TEXT NOT NULL,
    details     TEXT NOT NULL
);

CREATE TABLE error_entry (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    at        INTEGER NOT NULL,
    operation TEXT NOT NULL,
    message   TEXT NOT NULL,
    context   TEXT NOT NULL
);

CREATE TABLE inbound_update (
    update_id   INTEGER PRIMARY KEY,
    received_at INTEGER NOT NULL,
    type        TEXT NOT NULL,
    payload     TEXT NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('new', 'done', 'failed')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    error_id    INTEGER
);

CREATE TABLE dialog_state (
    user_tg_id INTEGER PRIMARY KEY,
    flow       TEXT NOT NULL,
    step       TEXT NOT NULL DEFAULT '',
    meeting_id INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);

-- +goose StatementBegin
CREATE TRIGGER audit_entry_no_update
BEFORE UPDATE ON audit_entry
BEGIN
    SELECT RAISE(ABORT, 'audit_entry is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER audit_entry_no_delete
BEFORE DELETE ON audit_entry
BEGIN
    SELECT RAISE(ABORT, 'audit_entry is append-only');
END;
-- +goose StatementEnd

-- Текст, автор и время версии неизменяемы; флаг is_active меняется при выпуске новой версии.
-- +goose StatementBegin
CREATE TRIGGER template_version_no_update
BEFORE UPDATE ON template_version
WHEN NEW.id IS NOT OLD.id
    OR NEW.template_key IS NOT OLD.template_key
    OR NEW.version IS NOT OLD.version
    OR NEW.text IS NOT OLD.text
    OR NEW.author IS NOT OLD.author
    OR NEW.created_at IS NOT OLD.created_at
BEGIN
    SELECT RAISE(ABORT, 'template_version is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER template_version_no_delete
BEFORE DELETE ON template_version
BEGIN
    SELECT RAISE(ABORT, 'template_version is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER error_entry_no_delete
BEFORE DELETE ON error_entry
BEGIN
    SELECT RAISE(ABORT, 'error_entry is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER inbound_update_no_delete
BEFORE DELETE ON inbound_update
BEGIN
    SELECT RAISE(ABORT, 'inbound_update is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER membership_observation_no_delete
BEFORE DELETE ON membership_observation
BEGIN
    SELECT RAISE(ABORT, 'membership_observation is append-only');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER membership_observation_no_delete;
DROP TRIGGER inbound_update_no_delete;
DROP TRIGGER error_entry_no_delete;
DROP TRIGGER template_version_no_delete;
DROP TRIGGER template_version_no_update;
DROP TRIGGER audit_entry_no_delete;
DROP TRIGGER audit_entry_no_update;
DROP TABLE dialog_state;
DROP TABLE inbound_update;
DROP TABLE error_entry;
DROP TABLE audit_entry;
DROP TABLE setting_revision;
DROP TABLE setting;
DROP INDEX template_version_active;
DROP TABLE template_version;
DROP TABLE template;
DROP TABLE channel_publication;
DROP INDEX poster_asset_current;
DROP TABLE poster_asset;
DROP TABLE meeting_topic;
DROP TABLE meeting;
DROP TABLE membership_observation;
DROP TABLE club_user;
