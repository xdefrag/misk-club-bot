-- +goose Up
-- Время нажатия от начала реплики: от него зависят очки за попадание.
ALTER TABLE game_tap ADD COLUMN elapsed_ms INTEGER NOT NULL DEFAULT 0 CHECK (elapsed_ms >= 0);

-- Имя игрока для таблиц рекордов, как в аркадных автоматах: до четырёх символов.
CREATE TABLE game_player (
    user_tg_id INTEGER PRIMARY KEY REFERENCES club_user(tg_id),
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 4),
    updated_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE game_player;
ALTER TABLE game_tap DROP COLUMN elapsed_ms;
