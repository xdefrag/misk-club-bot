-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.me.survey_title', '[]', 'Заголовок открытой анкеты в «Моё»'),
    ('site.miniapp.me.attended', '[]', 'Пометка встречи, на которой был участник'),
    ('site.miniapp.me.answer_accepted', '[]', 'Ответ принят, итоги ещё закрыты'),
    ('site.miniapp.me.rating_label', '[]', 'Подпись средней оценки'),
    ('site.miniapp.me.votes_label', '[]', 'Подпись списка тем с голосами'),
    ('site.miniapp.me.votes_count', '[]', 'Подпись числа голосов для экранных чтецов'),
    ('site.miniapp.me.all_results', '[]', 'Ссылка на все итоги'),
    ('site.miniapp.me.results_waiting', '[]', 'Анкета открыта, порог не набран'),
    ('site.miniapp.me.results_none', '[]', 'Анкета закрыта без итогов'),
    ('site.miniapp.me.results_none_note', '[]', 'Почему итогов нет'),
    ('site.miniapp.me.results_error', '[]', 'Сбой загрузки итогов'),
    ('site.miniapp.me.back', '[]', 'Возврат в «Моё»'),
    ('site.miniapp.me.votes_shown', '["Shown", "Total"]', 'Сколько тем показано из всех');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.me.survey_title', 1, 'Анкета после встречи', 'system', unixepoch(), 1),
    ('site.miniapp.me.attended', 1, 'Вы были', 'system', unixepoch(), 1),
    ('site.miniapp.me.answer_accepted', 1, 'Ваш ответ принят.', 'system', unixepoch(), 1),
    ('site.miniapp.me.rating_label', 1, 'Средняя оценка из 10', 'system', unixepoch(), 1),
    ('site.miniapp.me.votes_label', 1, 'Голоса за темы', 'system', unixepoch(), 1),
    ('site.miniapp.me.votes_count', 1, 'Голосов:', 'system', unixepoch(), 1),
    ('site.miniapp.me.all_results', 1, 'Все итоги', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_waiting', 1, 'Ждём ответы', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_none', 1, 'Итогов нет', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_none_note', 1, 'Анкета закрыта: ответили меньше половины тех, кто был.', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_error', 1, 'Не удалось загрузить итоги. Попробуйте позже.', 'system', unixepoch(), 1),
    ('site.miniapp.me.back', 1, '← Моё', 'system', unixepoch(), 1),
    ('site.miniapp.me.votes_shown', 1, '{{.Shown}} из {{.Total}}', 'system', unixepoch(), 1);

-- На проде уже могут быть версии, добавленные вручную, поэтому номер считается от последней.
UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.rsvp_title' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.rsvp_title', MAX(version) + 1, 'Ближайшая встреча', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.rsvp_title';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.results_title' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.results_title', MAX(version) + 1, 'Итоги ваших встреч', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.results_title';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.results_empty' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.results_empty', MAX(version) + 1, 'Здесь появятся итоги встреч, на которых вы были.', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.results_empty';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.survey_open' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.survey_open', MAX(version) + 1, 'Анкета ещё открыта, итоги могут измениться.', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.survey_open';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.survey_link' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.survey_link', MAX(version) + 1, 'Ответить', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.survey_link';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.me.summary_locked' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.me.summary_locked', MAX(version) + 1, 'Итоги откроются, когда ответит половина тех, кто был.', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.me.summary_locked';

UPDATE template_version SET is_active = 0 WHERE template_key = 'site.miniapp.survey.attendance_required' AND is_active = 1;
INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.miniapp.survey.attendance_required', MAX(version) + 1, 'Анкета и итоги доступны тем, кто отметил «Буду» и был на встрече.', 'system', unixepoch(), 1
FROM template_version WHERE template_key = 'site.miniapp.survey.attendance_required';

-- +goose Down
SELECT 1;
