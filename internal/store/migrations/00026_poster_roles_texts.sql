-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.btn.tg_poster', '[]', 'Кнопка загрузки ручной афиши для Telegram'),
    ('bot.btn.rebuild_poster', '[]', 'Кнопка пересборки афиши для Telegram'),
    ('bot.meeting.ask_tg_poster', '[]', 'Запрос афиши для Telegram'),
    ('bot.meeting.poster_recompressed', '[]', 'Предупреждение о пережатом Telegram фото'),
    ('bot.meeting.poster_format_error', '[]', 'Ошибка формата изображения'),
    ('bot.meeting.poster_size_error', '[]', 'Ошибка размера изображения');

UPDATE template_version
SET is_active = 0
WHERE template_key IN ('bot.btn.replace_poster', 'bot.meeting.ask_poster') AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.btn.replace_poster', 2, 'Иллюстрация', 'system', unixepoch(), 1),
    ('bot.btn.tg_poster', 1, 'Афиша для Telegram', 'system', unixepoch(), 1),
    ('bot.btn.rebuild_poster', 1, 'Собрать афишу заново', 'system', unixepoch(), 1),
    ('bot.meeting.ask_poster', 2, 'Отправьте иллюстрацию для сайта файлом PNG, JPEG или WebP до 10 МБ.', 'system', unixepoch(), 1),
    ('bot.meeting.ask_tg_poster', 1, 'Отправьте афишу для Telegram файлом PNG, JPEG или WebP до 10 МБ.', 'system', unixepoch(), 1),
    ('bot.meeting.poster_recompressed', 1, 'Telegram пережал фото в JPEG. Для лучшего качества пришлите картинку файлом.', 'system', unixepoch(), 1),
    ('bot.meeting.poster_format_error', 1, 'Неподдерживаемый формат: нужен PNG, JPEG или WebP.', 'system', unixepoch(), 1),
    ('bot.meeting.poster_size_error', 1, 'Файл больше 10 МБ. Пришлите картинку меньше.', 'system', unixepoch(), 1);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE (template_key = 'bot.btn.replace_poster' AND version = 2)
   OR (template_key = 'bot.meeting.ask_poster' AND version = 2)
   OR template_key IN (
       'bot.btn.tg_poster',
       'bot.btn.rebuild_poster',
       'bot.meeting.ask_tg_poster',
       'bot.meeting.poster_recompressed',
       'bot.meeting.poster_format_error',
       'bot.meeting.poster_size_error'
   );

UPDATE template_version
SET is_active = 1
WHERE (template_key = 'bot.btn.replace_poster' AND version = 1)
   OR (template_key = 'bot.meeting.ask_poster' AND version = 1);
