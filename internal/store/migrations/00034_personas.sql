-- +goose Up
CREATE TABLE game_cast (
    level_id INTEGER NOT NULL REFERENCES game_level(id) ON DELETE CASCADE,
    role     TEXT NOT NULL CHECK (role IN ('left', 'right')),
    persona  TEXT NOT NULL,
    PRIMARY KEY (level_id, role)
);

INSERT INTO game_cast (level_id, role, persona)
SELECT id, 'left', 'burroughs' FROM game_level;

INSERT INTO game_cast (level_id, role, persona)
SELECT id, 'right', 'mission' FROM game_level;

CREATE TABLE game_line_new (
    level_id     INTEGER NOT NULL REFERENCES game_level(id) ON DELETE CASCADE,
    position     INTEGER NOT NULL,
    role         TEXT NOT NULL CHECK (role IN ('left', 'right')),
    text         TEXT NOT NULL,
    hold_ms      INTEGER CHECK (hold_ms IS NULL OR hold_ms > 0),
    answer_start INTEGER NOT NULL CHECK (answer_start >= 0),
    answer_end   INTEGER NOT NULL CHECK (answer_end > answer_start),
    label        TEXT NOT NULL,
    PRIMARY KEY (level_id, position),
    FOREIGN KEY (level_id, role) REFERENCES game_cast(level_id, role)
);

INSERT INTO game_line_new (level_id, position, role, text, hold_ms, answer_start, answer_end, label)
SELECT level_id, position,
       CASE speaker WHEN 'burroughs' THEN 'left' WHEN 'mission' THEN 'right' END,
       text, hold_ms, answer_start, answer_end, label
FROM game_line;

DROP TABLE game_line;
ALTER TABLE game_line_new RENAME TO game_line;

CREATE TABLE persona (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_tg_id INTEGER NOT NULL UNIQUE REFERENCES club_user(tg_id),
    base        TEXT NOT NULL,
    name        TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 32),
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE item (
    slug  TEXT PRIMARY KEY,
    slot  TEXT NOT NULL CHECK (slot IN ('head', 'face', 'neck', 'body', 'legs', 'hand')),
    title TEXT NOT NULL CHECK (length(title) > 0),
    UNIQUE (slug, slot)
);

CREATE TABLE persona_item (
    persona_id INTEGER NOT NULL REFERENCES persona(id) ON DELETE CASCADE,
    slot       TEXT NOT NULL,
    item       TEXT NOT NULL,
    PRIMARY KEY (persona_id, slot),
    FOREIGN KEY (item, slot) REFERENCES item(slug, slot)
);

INSERT INTO template (key, allowed_vars, description) VALUES
    ('persona.burroughs.name', '[]', 'Имя персоны Берроуз'),
    ('persona.burroughs.alt', '[]', 'Описание персоны Берроуз'),
    ('persona.mission.name', '[]', 'Имя персоны Миссион'),
    ('persona.mission.alt', '[]', 'Описание персоны Миссион'),
    ('persona.lemur.name', '[]', 'Имя персоны Лемур'),
    ('persona.lemur.alt', '[]', 'Описание персоны Лемур');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'persona.burroughs.name', 1, text, 'system', unixepoch(), 1
FROM template_version
WHERE template_key = 'site.miniapp.games.speaker_burroughs' AND is_active = 1
ORDER BY version DESC LIMIT 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'persona.burroughs.alt', 1, text, 'system', unixepoch(), 1
FROM template_version
WHERE template_key = 'site.miniapp.games.burroughs_alt' AND is_active = 1
ORDER BY version DESC LIMIT 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'persona.mission.name', 1, text, 'system', unixepoch(), 1
FROM template_version
WHERE template_key = 'site.miniapp.games.speaker_mission' AND is_active = 1
ORDER BY version DESC LIMIT 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'persona.mission.alt', 1, text, 'system', unixepoch(), 1
FROM template_version
WHERE template_key = 'site.miniapp.games.captain_alt' AND is_active = 1
ORDER BY version DESC LIMIT 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('persona.lemur.name', 1, 'Лемур', 'system', unixepoch(), 1),
    ('persona.lemur.alt', 1, 'Лемур курит', 'system', unixepoch(), 1);

-- +goose Down
CREATE TABLE game_line_old (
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

INSERT INTO game_line_old (level_id, position, speaker, text, hold_ms, answer_start, answer_end, label)
SELECT level_id, position,
       CASE role WHEN 'left' THEN 'burroughs' WHEN 'right' THEN 'mission' END,
       text, hold_ms, answer_start, answer_end, label
FROM game_line;

DROP TABLE game_line;
ALTER TABLE game_line_old RENAME TO game_line;

DROP TABLE persona_item;
DROP TABLE persona;
DROP TABLE item;
DROP TABLE game_cast;
