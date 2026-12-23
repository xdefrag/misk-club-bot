-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.survey.no_attendees', '[]', 'На встрече нет отметок «Буду»'),
    ('site.miniapp.survey.attendance_required', '[]', 'Анкета доступна только с отметкой «Буду»');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.survey.no_attendees', 1, 'У встречи нет отметок «Буду» — на анкету некому ответить.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.attendance_required', 1, 'Анкета доступна тем, кто отметил «Буду» и был на встрече.', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
