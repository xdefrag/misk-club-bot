-- +goose Up
CREATE TABLE game_level (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    game     TEXT NOT NULL,
    slug     TEXT NOT NULL,
    title    TEXT NOT NULL,
    position INTEGER NOT NULL,
    type_ms  INTEGER NOT NULL CHECK (type_ms > 0),
    hold_ms  INTEGER NOT NULL CHECK (hold_ms > 0),
    UNIQUE (game, slug)
);

CREATE TABLE game_line (
    level_id     INTEGER NOT NULL REFERENCES game_level(id) ON DELETE CASCADE,
    position     INTEGER NOT NULL,
    speaker      TEXT NOT NULL CHECK (speaker IN ('burroughs', 'mission')),
    text         TEXT NOT NULL,
    hold_ms      INTEGER CHECK (hold_ms IS NULL OR hold_ms > 0),
    answer_start INTEGER NOT NULL CHECK (answer_start >= 0),
    answer_end   INTEGER NOT NULL CHECK (answer_end > answer_start),
    label        TEXT NOT NULL,
    PRIMARY KEY (level_id, position)
);

CREATE TABLE game_run (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    token_hash  TEXT NOT NULL UNIQUE,
    level_id    INTEGER NOT NULL REFERENCES game_level(id),
    user_tg_id  INTEGER NOT NULL REFERENCES club_user(tg_id),
    lines_total INTEGER NOT NULL CHECK (lines_total > 0),
    started_at  INTEGER NOT NULL,
    finished_at INTEGER,
    score       INTEGER NOT NULL DEFAULT 0 CHECK (score >= 0),
    hits        INTEGER NOT NULL DEFAULT 0 CHECK (hits >= 0)
);

CREATE INDEX game_run_level_finished ON game_run(level_id, finished_at);
CREATE INDEX game_run_user ON game_run(user_tg_id, level_id, finished_at);

-- game_tap не ссылается на game_line: реплики при повторном импорте заменяются,
-- а история и очки остаются.
CREATE TABLE game_tap (
    run_id        INTEGER NOT NULL REFERENCES game_run(id) ON DELETE CASCADE,
    line_position INTEGER NOT NULL,
    char_index    INTEGER NOT NULL CHECK (char_index >= 0),
    hit           INTEGER NOT NULL CHECK (hit IN (0, 1)),
    points        INTEGER NOT NULL DEFAULT 0 CHECK (points >= 0),
    label         TEXT NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL,
    UNIQUE (run_id, line_position)
);

-- +goose Down
DROP TABLE game_tap;
DROP INDEX game_run_user;
DROP INDEX game_run_level_finished;
DROP TABLE game_run;
DROP TABLE game_line;
DROP TABLE game_level;
