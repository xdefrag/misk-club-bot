-- +goose Up
UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'announcement',
    5,
    '{{if .Title}}{{.Title}}{{else}}TBD{{end}}

📅 {{.DateNumeric}} {{.Time}}
📍 {{if .Place}}{{.Place}}{{else}}<a href="https://t.me/cardak_caja/670">Чердак Чая</a>, Белград{{end}}
{{if .Description}}
{{.Description}}
{{end}}
Темы

{{if .Topics}}{{.Topics}}{{else}}TBD{{end}}

Цена: 500rsd + <a href="https://t.me/cardak_caja/645?single">чай</a>',
    'system',
    unixepoch(),
    1
);

UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.meeting.card' AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'bot.meeting.card',
    4,
    '{{if .Status}}{{.Status}}

{{end}}{{if .Title}}{{.Title}}{{else}}TBD{{end}}

📅 {{.DateNumeric}} {{.Time}}
📍 {{.Place}}
{{if .Description}}
{{.Description}}
{{end}}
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
WHERE template_key = 'announcement' AND version = 5;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'announcement' AND version = 4;

UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.meeting.card' AND version = 4;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'bot.meeting.card' AND version = 3;
