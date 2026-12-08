-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.btn.applications_active', '[]', 'Кнопка активных заявок'),
    ('bot.btn.applications_history', '[]', 'Кнопка истории заявок');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.btn.applications_active', 1, 'Активные заявки', 'system', unixepoch(), 1),
    ('bot.btn.applications_history', 1, 'История заявок', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key IN (
    'bot.btn.applications_active',
    'bot.btn.applications_history'
);

DELETE FROM template WHERE key IN (
    'bot.btn.applications_active',
    'bot.btn.applications_history'
);
