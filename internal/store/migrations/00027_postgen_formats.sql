-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.postgen.format_label', '[]', 'Подпись выбора формата иллюстрации'),
    ('site.postgen.format_2x3', '[]', 'Формат 2:3'),
    ('site.postgen.format_1x1', '[]', 'Формат 1:1'),
    ('site.postgen.preview_tg_heading', '[]', 'Заголовок превью афиши для Telegram'),
    ('site.postgen.preview_tg_title_label', '[]', 'Подпись поля пробного названия'),
    ('site.postgen.preview_tg_title_placeholder', '[]', 'Подсказка поля пробного названия');

UPDATE template_version
SET is_active = 0
WHERE template_key IN ('site.postgen.preview_heading', 'site.postgen.download_telegram')
  AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.postgen.preview_heading', 2, 'На сайте', 'system', unixepoch(), 1),
    ('site.postgen.format_label', 1, 'Формат', 'system', unixepoch(), 1),
    ('site.postgen.format_2x3', 1, '2:3', 'system', unixepoch(), 1),
    ('site.postgen.format_1x1', 1, '1:1', 'system', unixepoch(), 1),
    ('site.postgen.preview_tg_heading', 1, 'В Telegram', 'system', unixepoch(), 1),
    ('site.postgen.preview_tg_title_label', 1, 'Пробное название', 'system', unixepoch(), 1),
    ('site.postgen.preview_tg_title_placeholder', 1, 'Название встречи', 'system', unixepoch(), 1);

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE (template_key = 'site.postgen.preview_heading' AND version = 2)
   OR template_key IN (
       'site.postgen.format_label',
       'site.postgen.format_2x3',
       'site.postgen.format_1x1',
       'site.postgen.preview_tg_heading',
       'site.postgen.preview_tg_title_label',
       'site.postgen.preview_tg_title_placeholder'
   );

UPDATE template_version
SET is_active = 1
WHERE (template_key = 'site.postgen.preview_heading' AND version = 1)
   OR (template_key = 'site.postgen.download_telegram' AND version = 1);
