-- +goose Up
UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.meeting.card' AND is_active = 1;

UPDATE template
SET allowed_vars = '["Status","Weekday","Date","DateNumeric","Time","Place","Publication","Topics"]'
WHERE key = 'bot.meeting.card';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'bot.meeting.card',
    2,
    '{{.Status}}

⌛ {{.DateNumeric}} {{.Time}}
📍 {{.Place}}

Темы

{{.Topics}}

Публикация: {{.Publication}}',
    'system',
    unixepoch(),
    1
);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.meeting.card' AND version = 2;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'bot.meeting.card' AND version = 1;

UPDATE template
SET allowed_vars = '["Status","Weekday","Date","Time","Place","Publication","Topics"]'
WHERE key = 'bot.meeting.card';
