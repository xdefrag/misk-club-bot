-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.start.member', '["Name"]', 'Приветствие участника клуба'),
    ('site.miniapp.games.replay', '[]', 'Кнопка повторной игры');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.start.member', 1, 'Здравствуйте, {{.Name}}! Вы участник клуба. Встречи, архив и игры — в приложении клуба.', 'system', unixepoch(), 1),
    ('site.miniapp.games.replay', 1, 'Переиграть', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
