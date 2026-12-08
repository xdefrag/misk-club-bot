-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.rsvp.too_early', '[]', 'Коррекция отметки доступна только после начала встречи');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.rsvp.too_early', 1, 'Снять отметку можно только после начала встречи.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key = 'bot.rsvp.too_early';
DELETE FROM template WHERE key = 'bot.rsvp.too_early';
