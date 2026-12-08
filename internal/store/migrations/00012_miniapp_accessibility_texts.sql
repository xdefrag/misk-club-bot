-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.poster_alt', '["Date"]', 'Подпись афиши Mini App'),
    ('site.miniapp.meeting_title', '["Date"]', 'Скрытый заголовок встречи Mini App');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.poster_alt', 1, 'Афиша встречи {{.Date}}', 'system', unixepoch(), 1),
    ('site.miniapp.meeting_title', 1, 'Встреча {{.Date}}', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
