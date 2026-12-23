-- +goose Up
UPDATE template SET allowed_vars = '["Date", "Title"]' WHERE key = 'survey.chat.message';

UPDATE template_version SET is_active = 0 WHERE template_key = 'survey.chat.message' AND is_active = 1;

-- На проде уже может быть версия, добавленная вручную, поэтому номер считается от последней.
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'survey.chat.message', MAX(version) + 1, 'Конфиденты, спасибо за участие в последней встрече{{if .Title}} {{.Title}}{{end}}!

Молим, дайте нам обратной связи, чтобы мы знали, что мы делаем хорошо и делали больше хорошего, чем не хорошего.

Каждый ответ важен.

Благодарим сердечно заранее.', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'survey.chat.message';

-- +goose Down
SELECT 1;
