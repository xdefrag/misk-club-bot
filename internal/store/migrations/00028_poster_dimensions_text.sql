-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.meeting.poster_dimensions_error', '[]', 'Ошибка размеров изображения в пикселях');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.meeting.poster_dimensions_error', 1, 'Картинка слишком большая или слишком вытянутая. Сторона — до 8000 px. Для афиши в Telegram сумма сторон — до 10 000 px, а длинная сторона — не больше чем в 20 раз длиннее короткой.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key = 'bot.meeting.poster_dimensions_error';
DELETE FROM template WHERE key = 'bot.meeting.poster_dimensions_error';
