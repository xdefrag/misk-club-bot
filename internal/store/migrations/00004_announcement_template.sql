-- +goose Up
UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND is_active = 1;

UPDATE template
SET allowed_vars = '["ClubName","Weekday","Date","DateNumeric","Time","Place","Topics"]'
WHERE key = 'announcement';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'announcement',
    2,
    '😅 TBD

⌛ {{.DateNumeric}} {{.Time}}
📍 {{if .Place}}{{.Place}}{{else}}<a href="https://t.me/cardak_caja/670">Чердак Чая</a>, Белград{{end}}

Темы

{{if .Topics}}{{.Topics}}{{else}}TBD{{end}}

Цена: 500rsd + <a href="https://t.me/cardak_caja/645?single">чай</a>',
    'system',
    unixepoch(),
    1
);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND version = 2;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'announcement' AND version = 1;

UPDATE template
SET allowed_vars = '["ClubName","Weekday","Date","Time","Place","Topics"]'
WHERE key = 'announcement';
