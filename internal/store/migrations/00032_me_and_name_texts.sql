-- +goose Up
-- Короткие ответы: в «Моё» они стоят крупно рядом с датой.
UPDATE template_version
SET is_active = 0
WHERE template_key IN (
    'site.miniapp.me.rsvp_state_yes', 'site.miniapp.me.rsvp_state_no', 'site.miniapp.me.rsvp_state_none',
    'site.miniapp.me.rsvp_state_withdrawn', 'site.miniapp.me.rsvp_state_removed'
) AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.me.rsvp_state_yes', 2, 'Буду', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_no', 2, 'Не буду', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_none', 2, 'Нет ответа', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_withdrawn', 2, 'Отозван', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_removed', 2, 'Отметка снята', 'system', unixepoch(), 1);

INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.games.level', '[]', 'Подпись номера уровня'),
    ('site.miniapp.games.lines_count', '[]', 'Подпись числа реплик уровня'),
    ('site.miniapp.games.start', '[]', 'Кнопка запуска уровня'),
    ('site.miniapp.games.rule_1', '[]', 'Правила игры, пункт 1'),
    ('site.miniapp.games.rule_2', '[]', 'Правила игры, пункт 2'),
    ('site.miniapp.games.rule_3', '[]', 'Правила игры, пункт 3'),
    ('site.miniapp.games.miss', '[]', 'Штамп промаха'),
    ('site.miniapp.games.record', '[]', 'Метка личного рекорда'),
    ('site.miniapp.games.next', '[]', 'Кнопка после результата'),
    ('site.miniapp.games.name_heading', '[]', 'Заголовок ввода имени'),
    ('site.miniapp.games.name_done', '[]', 'Кнопка сохранения имени'),
    ('site.miniapp.games.name_error', '[]', 'Ошибка сохранения имени'),
    ('site.miniapp.games.name_erase', '[]', 'Кнопка стирания буквы'),
    ('site.miniapp.games.name_slot', '[]', 'Подпись ячейки имени');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.games.level', 1, 'Уровень', 'system', unixepoch(), 1),
    ('site.miniapp.games.lines_count', 1, 'Реплик', 'system', unixepoch(), 1),
    ('site.miniapp.games.start', 1, 'Начать', 'system', unixepoch(), 1),
    ('site.miniapp.games.rule_1', 1, 'На стыке слов спрятано ещё одно слово.', 'system', unixepoch(), 1),
    ('site.miniapp.games.rule_2', 1, 'Нажмите на него. Попытка одна.', 'system', unixepoch(), 1),
    ('site.miniapp.games.rule_3', 1, 'Сразу — 100 очков, в конце — 30.', 'system', unixepoch(), 1),
    ('site.miniapp.games.miss', 1, 'Мимо', 'system', unixepoch(), 1),
    ('site.miniapp.games.record', 1, 'Рекорд', 'system', unixepoch(), 1),
    ('site.miniapp.games.next', 1, 'Дальше', 'system', unixepoch(), 1),
    ('site.miniapp.games.name_heading', 1, 'Введите имя', 'system', unixepoch(), 1),
    ('site.miniapp.games.name_done', 1, 'Готово', 'system', unixepoch(), 1),
    ('site.miniapp.games.name_error', 1, 'Не удалось сохранить имя. Попробуйте ещё раз.', 'system', unixepoch(), 1),
    ('site.miniapp.games.name_erase', 1, 'Стереть', 'system', unixepoch(), 1),
    ('site.miniapp.games.name_slot', 1, 'Буква', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
