-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.survey.too_large', '[]', 'Ответ анкеты превышает лимит запроса');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.survey.too_large', 1, 'Ответ слишком длинный. Сократите комментарий и отправьте снова.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key = 'site.miniapp.survey.too_large';
DELETE FROM template WHERE key = 'site.miniapp.survey.too_large';
