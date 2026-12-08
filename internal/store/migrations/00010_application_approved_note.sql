-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.app.approved_note', '[]', 'Пометка об уже принятом одобрении');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.app.approved_note', 1, 'Решение уже принято. Заявка не истекает и закроется после вступления в клуб.', 'system', unixepoch(), 1);

UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.app.card' AND is_active = 1;

UPDATE template
SET allowed_vars = '["Status","Name","Username","UserID","ApplicationID","Date","Message","Note"]'
WHERE key = 'bot.app.card';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES (
    'bot.app.card',
    2,
    'Заявка #{{.ApplicationID}}
Статус: {{.Status}}
Дата: {{.Date}}
Имя: {{.Name}}
Username: {{if .Username}}@{{.Username}}{{else}}—{{end}}
Telegram ID: {{.UserID}}

Текст заявки:
{{.Message}}{{if .Note}}

{{.Note}}{{end}}',
    'system',
    unixepoch(),
    1
);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.app.card' AND version = 2;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'bot.app.card' AND version = 1;

UPDATE template
SET allowed_vars = '["Status","Name","Username","UserID","ApplicationID","Date","Message"]'
WHERE key = 'bot.app.card';

DELETE FROM template_version WHERE template_key = 'bot.app.approved_note';
DELETE FROM template WHERE key = 'bot.app.approved_note';
