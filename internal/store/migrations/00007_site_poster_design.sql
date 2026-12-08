-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.home.heading', '[]', 'Заголовок главной страницы'),
    ('site.join_link_text', '[]', 'Ссылка на вступление в клуб'),
    ('site.archive_link_text', '[]', 'Ссылка на архив встреч'),
    ('site.footer_text', '[]', 'Текст футера'),
    ('site.waiting_link_text', '[]', 'Текст ожидания встречи'),
    ('site.back_archive_text', '[]', 'Ссылка назад в архив'),
    ('site.not_found_title', '[]', 'Заголовок страницы 404'),
    ('site.back_home_text', '[]', 'Ссылка на главную со страницы 404'),
    ('site.archive.empty', '[]', 'Пустой архив'),
    ('site.archive.no_topics', '[]', 'Нет тем в архиве'),
    ('site.meta.archive.title', '[]', 'SEO-заголовок архива'),
    ('site.meta.archive.description', '[]', 'SEO-описание архива');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.home.heading', 1, 'Институт Мискатоник', 'system', unixepoch(), 1),
    ('site.join_link_text', 1, 'Участвовать →', 'system', unixepoch(), 1),
    ('site.archive_link_text', 1, 'Архив встреч →', 'system', unixepoch(), 1),
    ('site.footer_text', 1, 'ИНСТИТУТ МИСКАТОНИК', 'system', unixepoch(), 1),
    ('site.waiting_link_text', 1, 'В ожидании встречи...', 'system', unixepoch(), 1),
    ('site.back_archive_text', 1, '← Архив встреч', 'system', unixepoch(), 1),
    ('site.not_found_title', 1, 'Страница не найдена', 'system', unixepoch(), 1),
    ('site.back_home_text', 1, '← На главную', 'system', unixepoch(), 1),
    ('site.archive.empty', 1, 'В архиве пока нет встреч.', 'system', unixepoch(), 1),
    ('site.archive.no_topics', 1, 'Темы не указаны', 'system', unixepoch(), 1),
    ('site.meta.archive.title', 1, 'Архив встреч — Институт Мискатоник', 'system', unixepoch(), 1),
    ('site.meta.archive.description', 1, 'Прошедшие встречи клуба Институт Мискатоник: даты и темы.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key IN (
    'site.home.heading',
    'site.join_link_text',
    'site.archive_link_text',
    'site.footer_text',
    'site.waiting_link_text',
    'site.back_archive_text',
    'site.not_found_title',
    'site.back_home_text',
    'site.archive.empty',
    'site.archive.no_topics',
    'site.meta.archive.title',
    'site.meta.archive.description'
);

DELETE FROM template WHERE key IN (
    'site.home.heading',
    'site.join_link_text',
    'site.archive_link_text',
    'site.footer_text',
    'site.waiting_link_text',
    'site.back_archive_text',
    'site.not_found_title',
    'site.back_home_text',
    'site.archive.empty',
    'site.archive.no_topics',
    'site.meta.archive.title',
    'site.meta.archive.description'
);
