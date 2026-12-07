-- +goose Up
ALTER TABLE meeting ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE meeting ADD COLUMN description TEXT NOT NULL DEFAULT '';

UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND is_active = 1;

UPDATE template
SET allowed_vars = '["ClubName","Weekday","Date","DateNumeric","Time","Place","Topics","Title","Description"]'
WHERE key = 'announcement';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'announcement',
    3,
    '{{if .Title}}{{.Title}}{{else}}TBD{{end}}
{{if .Description}}
{{.Description}}
{{end}}
📅 {{.DateNumeric}} {{.Time}}
📍 {{if .Place}}{{.Place}}{{else}}<a href="https://t.me/cardak_caja/670">Чердак Чая</a>, Белград{{end}}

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

UPDATE template
SET allowed_vars = '["Status","Weekday","Date","DateNumeric","Time","Place","Publication","Topics","Title","Description"]'
WHERE key = 'bot.meeting.card';

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
VALUES (
    'bot.meeting.card',
    3,
    '{{if .Status}}{{.Status}}

{{end}}{{if .Title}}{{.Title}}{{else}}TBD{{end}}
{{if .Description}}
{{.Description}}
{{end}}
📅 {{.DateNumeric}} {{.Time}}
📍 {{.Place}}

Темы

{{.Topics}}

Публикация: {{.Publication}}',
    'system',
    unixepoch(),
    1
);

INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.btn.edit_title', '[]', 'Кнопка изменения названия встречи'),
    ('bot.btn.edit_description', '[]', 'Кнопка изменения описания встречи'),
    ('bot.btn.skip', '[]', 'Кнопка пропуска необязательного ввода'),
    ('bot.meeting.ask_title', '[]', 'Запрос названия встречи'),
    ('bot.meeting.ask_description', '[]', 'Запрос описания встречи'),
    ('bot.meeting.title_required', '[]', 'Пустое название встречи');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.btn.edit_title', 1, 'Изменить название', 'system', unixepoch(), 1),
    ('bot.btn.edit_description', 1, 'Изменить описание', 'system', unixepoch(), 1),
    ('bot.btn.skip', 1, 'Пропустить', 'system', unixepoch(), 1),
    ('bot.meeting.ask_title', 1, 'Отправьте название встречи одним сообщением.', 'system', unixepoch(), 1),
    ('bot.meeting.ask_description', 1, 'Отправьте описание встречи одним сообщением или нажмите «Пропустить».', 'system', unixepoch(), 1),
    ('bot.meeting.title_required', 1, 'Название встречи не может быть пустым. Отправьте название одним сообщением.', 'system', unixepoch(), 1);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE template_key = 'announcement' AND version = 3;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'announcement' AND version = 2;

UPDATE template
SET allowed_vars = '["ClubName","Weekday","Date","DateNumeric","Time","Place","Topics"]'
WHERE key = 'announcement';

UPDATE template_version
SET is_active = 0
WHERE template_key = 'bot.meeting.card' AND version = 3;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'bot.meeting.card' AND version = 2;

UPDATE template
SET allowed_vars = '["Status","Weekday","Date","DateNumeric","Time","Place","Publication","Topics"]'
WHERE key = 'bot.meeting.card';

UPDATE template_version
SET is_active = 0
WHERE template_key IN (
    'bot.btn.edit_title',
    'bot.btn.edit_description',
    'bot.btn.skip',
    'bot.meeting.ask_title',
    'bot.meeting.ask_description',
    'bot.meeting.title_required'
);

ALTER TABLE meeting DROP COLUMN description;
ALTER TABLE meeting DROP COLUMN title;
