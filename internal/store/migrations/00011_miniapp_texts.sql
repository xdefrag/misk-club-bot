-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.nav.label', '[]', 'Подпись навигации Mini App'),
    ('site.miniapp.nav.afisha', '[]', 'Раздел «Афиша» Mini App'),
    ('site.miniapp.nav.archive', '[]', 'Раздел «Архив» Mini App'),
    ('site.miniapp.nav.me', '[]', 'Раздел «Моё» Mini App'),
    ('site.miniapp.apply', '[]', 'Переход к заявке из Mini App'),
    ('site.miniapp.me.title', '[]', 'Заголовок страницы «Моё» Mini App'),
    ('site.miniapp.me.heading', '[]', 'Заголовок раздела «Моё» Mini App'),
    ('site.miniapp.me.guest', '[]', 'Гостевое состояние «Моё»'),
    ('site.miniapp.me.checking', '[]', 'Проверка доступа в «Моё»'),
    ('site.miniapp.me.telegram_required', '[]', 'Нужно открыть через Telegram'),
    ('site.miniapp.me.auth_expired', '[]', 'Данные авторизации устарели'),
    ('site.miniapp.me.auth_error', '[]', 'Ошибка проверки доступа'),
    ('site.miniapp.me.member', '[]', 'Подтверждённое членство'),
    ('site.miniapp.me.nonmember', '[]', 'Состояние неучастника'),
    ('site.miniapp.me.rsvp_title', '[]', 'Блок отметок участия'),
    ('site.miniapp.me.rsvp_empty', '[]', 'Пустое состояние отметок участия'),
    ('site.miniapp.me.results_title', '[]', 'Блок итогов встреч'),
    ('site.miniapp.me.results_empty', '[]', 'Пустое состояние итогов встреч');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.nav.label', 1, 'Разделы приложения', 'system', unixepoch(), 1),
    ('site.miniapp.nav.afisha', 1, 'Афиша', 'system', unixepoch(), 1),
    ('site.miniapp.nav.archive', 1, 'Архив', 'system', unixepoch(), 1),
    ('site.miniapp.nav.me', 1, 'Моё', 'system', unixepoch(), 1),
    ('site.miniapp.apply', 1, 'Подать заявку', 'system', unixepoch(), 1),
    ('site.miniapp.me.title', 1, 'Моё — Институт Мискатоник', 'system', unixepoch(), 1),
    ('site.miniapp.me.heading', 1, 'Моё', 'system', unixepoch(), 1),
    ('site.miniapp.me.guest', 1, 'Личные отметки и итоги доступны участникам клуба. Откройте приложение через Telegram или подайте заявку в боте.', 'system', unixepoch(), 1),
    ('site.miniapp.me.checking', 1, 'Проверяем доступ…', 'system', unixepoch(), 1),
    ('site.miniapp.me.telegram_required', 1, 'Откройте приложение через Telegram, чтобы увидеть личные данные.', 'system', unixepoch(), 1),
    ('site.miniapp.me.auth_expired', 1, 'Данные авторизации устарели. Откройте приложение заново из Telegram.', 'system', unixepoch(), 1),
    ('site.miniapp.me.auth_error', 1, 'Не удалось проверить доступ. Публичная афиша и архив остаются доступны.', 'system', unixepoch(), 1),
    ('site.miniapp.me.member', 1, 'Вы участник клуба.', 'system', unixepoch(), 1),
    ('site.miniapp.me.nonmember', 1, 'Личные данные доступны только участникам клуба. Подайте заявку в боте.', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_title', 1, 'Отметки участия', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_empty', 1, 'Данные появятся после запуска опросов.', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_title', 1, 'Итоги встреч', 'system', unixepoch(), 1),
    ('site.miniapp.me.results_empty', 1, 'Данные появятся после запуска опросов.', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
