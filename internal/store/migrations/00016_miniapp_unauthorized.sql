-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.unauthorized', '[]', 'Доступ к Mini App вне Telegram');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.unauthorized', 1, 'Не авторизован. Откройте приложение из Telegram.', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
