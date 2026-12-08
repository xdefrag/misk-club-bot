-- +goose Up
CREATE TABLE application (
    id                      INTEGER PRIMARY KEY AUTOINCREMENT,
    user_tg_id              INTEGER NOT NULL REFERENCES club_user(tg_id),
    message                 TEXT NOT NULL,
    applicant_name          TEXT NOT NULL DEFAULT '',
    applicant_username      TEXT NOT NULL DEFAULT '',
    status                  TEXT NOT NULL CHECK (status IN ('pending', 'approved_waiting', 'rejected', 'closed')),
    submitted_at            INTEGER NOT NULL,
    updated_at              INTEGER NOT NULL,
    previous_application_id INTEGER REFERENCES application(id),
    repeat_after            INTEGER
);

CREATE UNIQUE INDEX application_one_active ON application(user_tg_id)
WHERE status IN ('pending', 'approved_waiting');

CREATE TABLE application_decision (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id INTEGER NOT NULL UNIQUE REFERENCES application(id),
    decision       TEXT NOT NULL CHECK (decision IN ('approved', 'rejected')),
    admin_tg_id    INTEGER NOT NULL,
    admin_name     TEXT NOT NULL,
    decided_at     INTEGER NOT NULL,
    reason         TEXT
);

-- Текст, снимки заявителя, время подачи и ссылка на предыдущую заявку неизменяемы.
-- +goose StatementBegin
CREATE TRIGGER application_no_rewrite
BEFORE UPDATE ON application
WHEN NEW.id IS NOT OLD.id
    OR NEW.user_tg_id IS NOT OLD.user_tg_id
    OR NEW.message IS NOT OLD.message
    OR NEW.applicant_name IS NOT OLD.applicant_name
    OR NEW.applicant_username IS NOT OLD.applicant_username
    OR NEW.submitted_at IS NOT OLD.submitted_at
    OR NEW.previous_application_id IS NOT OLD.previous_application_id
BEGIN
    SELECT RAISE(ABORT, 'application submission fields are immutable');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER application_decision_no_update
BEFORE UPDATE ON application_decision
BEGIN
    SELECT RAISE(ABORT, 'application_decision is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER application_decision_no_delete
BEFORE DELETE ON application_decision
BEGIN
    SELECT RAISE(ABORT, 'application_decision is append-only');
END;
-- +goose StatementEnd

ALTER TABLE dialog_state ADD COLUMN application_id INTEGER NOT NULL DEFAULT 0;

INSERT INTO setting (key, value, updated_at) VALUES
    ('application.notification_recipients', '[]', unixepoch()),
    ('application.resubmission_delay_seconds', '604800', unixepoch());

INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.start.visitor', '["Name"]', 'Приветствие посетителя'),
    ('bot.menu.apply', '[]', 'Кнопка подачи заявки'),
    ('bot.menu.applications', '[]', 'Кнопка управления заявками'),
    ('bot.app.ask_text', '[]', 'Запрос текста заявки'),
    ('bot.app.text_required', '[]', 'Пустой текст заявки'),
    ('bot.app.already_member', '[]', 'Заявка отклонена проверкой членства'),
    ('bot.app.active_exists', '["Status","Date"]', 'Уже есть активная заявка'),
    ('bot.app.repeat_too_early', '["Date"]', 'Срок повторной подачи не истёк'),
    ('bot.app.status', '["Status","Date","Reason","RepeatAfter"]', 'Статус заявки для заявителя'),
    ('bot.app.submitted', '[]', 'Заявка принята'),
    ('bot.app.status.pending', '[]', 'Статус «На рассмотрении»'),
    ('bot.app.status.approved_waiting', '[]', 'Статус «Одобрена, ожидает добавления»'),
    ('bot.app.status.rejected', '[]', 'Статус «Отказана»'),
    ('bot.app.status.closed', '[]', 'Статус «Закрыта»'),
    ('bot.app.notification', '["Name","Username","UserID","ApplicationID","Date","Preview"]', 'Уведомление администраторам'),
    ('bot.app.card', '["Status","Name","Username","UserID","ApplicationID","Date","Message"]', 'Карточка заявки'),
    ('bot.app.queue.active', '["Count"]', 'Заголовок активных заявок'),
    ('bot.app.queue.history', '["Count"]', 'Заголовок истории заявок'),
    ('bot.app.empty_active', '[]', 'Активных заявок нет'),
    ('bot.app.empty_history', '[]', 'История заявок пуста'),
    ('bot.app.list_item', '["ID","Name","Date"]', 'Строка списка заявок'),
    ('bot.btn.approve', '[]', 'Кнопка одобрения заявки'),
    ('bot.btn.reject', '[]', 'Кнопка отказа по заявке'),
    ('bot.btn.open_application', '[]', 'Кнопка открытия заявки'),
    ('bot.btn.prev', '[]', 'Кнопка предыдущей страницы'),
    ('bot.btn.next', '[]', 'Кнопка следующей страницы'),
    ('bot.app.not_found', '[]', 'Заявка не найдена'),
    ('bot.app.decision_already', '["Status"]', 'Заявка уже рассмотрена'),
    ('bot.app.decision_done', '["Status"]', 'Решение по заявке сохранено'),
    ('bot.app.approved_user', '[]', 'Ответ заявителю об одобрении'),
    ('bot.app.rejected_user', '["Reason","Date"]', 'Ответ заявителю об отказе'),
    ('bot.app.ask_reason', '[]', 'Запрос причины отказа'),
    ('bot.app.reason_required', '[]', 'Пустая причина отказа'),
    ('welcome', '["Name"]', 'Приветствие при вступлении в чат');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.start.visitor', 1, 'Здравствуйте, {{.Name}}! Это бот клуба «Институт Мискатоник». Подайте заявку на вступление, и администратор её рассмотрит.', 'system', unixepoch(), 1),
    ('bot.menu.apply', 1, 'Подать заявку', 'system', unixepoch(), 1),
    ('bot.menu.applications', 1, 'Заявки', 'system', unixepoch(), 1),
    ('bot.app.ask_text', 1, 'Отправьте текст заявки одним сообщением. Администратор увидит его полностью.', 'system', unixepoch(), 1),
    ('bot.app.text_required', 1, 'Заявка не может быть пустой. Отправьте текст одним сообщением.', 'system', unixepoch(), 1),
    ('bot.app.already_member', 1, 'Вы уже состоите в клубе — заявка не нужна.', 'system', unixepoch(), 1),
    ('bot.app.active_exists', 1, 'У вас уже есть заявка «{{.Status}}» от {{.Date}}. Дождитесь решения администратора.', 'system', unixepoch(), 1),
    ('bot.app.repeat_too_early', 1, 'Повторная заявка будет доступна с {{.Date}}.', 'system', unixepoch(), 1),
    ('bot.app.status', 1, 'Ваша заявка: {{.Status}} от {{.Date}}.{{if .Reason}}
Причина отказа: {{.Reason}}{{end}}{{if .RepeatAfter}}
Повторная заявка доступна с {{.RepeatAfter}}.{{end}}', 'system', unixepoch(), 1),
    ('bot.app.submitted', 1, 'Заявка принята и отправлена администратору. Мы сообщим о решении.', 'system', unixepoch(), 1),
    ('bot.app.status.pending', 1, 'На рассмотрении', 'system', unixepoch(), 1),
    ('bot.app.status.approved_waiting', 1, 'Одобрена, ожидает добавления', 'system', unixepoch(), 1),
    ('bot.app.status.rejected', 1, 'Отказана', 'system', unixepoch(), 1),
    ('bot.app.status.closed', 1, 'Закрыта', 'system', unixepoch(), 1),
    ('bot.app.notification', 1, 'Новая заявка #{{.ApplicationID}} от {{.Name}} ({{if .Username}}@{{.Username}}{{else}}без username{{end}}, ID {{.UserID}}), {{.Date}}.

{{.Preview}}', 'system', unixepoch(), 1),
    ('bot.app.card', 1, 'Заявка #{{.ApplicationID}}
Статус: {{.Status}}
Дата: {{.Date}}
Имя: {{.Name}}
Username: {{if .Username}}@{{.Username}}{{else}}—{{end}}
Telegram ID: {{.UserID}}

Текст заявки:
{{.Message}}', 'system', unixepoch(), 1),
    ('bot.app.queue.active', 1, 'Активные заявки ({{.Count}}):', 'system', unixepoch(), 1),
    ('bot.app.queue.history', 1, 'История заявок ({{.Count}}):', 'system', unixepoch(), 1),
    ('bot.app.empty_active', 1, 'Активных заявок нет.', 'system', unixepoch(), 1),
    ('bot.app.empty_history', 1, 'История заявок пуста.', 'system', unixepoch(), 1),
    ('bot.app.list_item', 1, '#{{.ID}} {{.Name}} — {{.Date}}', 'system', unixepoch(), 1),
    ('bot.btn.approve', 1, 'Одобрить', 'system', unixepoch(), 1),
    ('bot.btn.reject', 1, 'Отказать', 'system', unixepoch(), 1),
    ('bot.btn.open_application', 1, 'Открыть заявку', 'system', unixepoch(), 1),
    ('bot.btn.prev', 1, '← Назад', 'system', unixepoch(), 1),
    ('bot.btn.next', 1, 'Вперёд →', 'system', unixepoch(), 1),
    ('bot.app.not_found', 1, 'Заявка не найдена.', 'system', unixepoch(), 1),
    ('bot.app.decision_already', 1, 'Решение уже принято или заявка изменилась. Текущий статус: {{.Status}}.', 'system', unixepoch(), 1),
    ('bot.app.decision_done', 1, 'Решение сохранено. Статус заявки: {{.Status}}.', 'system', unixepoch(), 1),
    ('bot.app.approved_user', 1, 'Ваша заявка одобрена. Администратор добавит вас в чат или канал клуба.', 'system', unixepoch(), 1),
    ('bot.app.rejected_user', 1, 'Ваша заявка отклонена.
Причина: {{.Reason}}
Повторная заявка доступна с {{.Date}}.', 'system', unixepoch(), 1),
    ('bot.app.ask_reason', 1, 'Отправьте причину отказа одним сообщением. Она будет отправлена заявителю.', 'system', unixepoch(), 1),
    ('bot.app.reason_required', 1, 'Причина отказа не может быть пустой. Отправьте текст причины.', 'system', unixepoch(), 1),
    ('welcome', 1, 'Добро пожаловать в клуб, {{.Name}}!', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key IN (
    'bot.start.visitor',
    'bot.menu.apply',
    'bot.menu.applications',
    'bot.app.ask_text',
    'bot.app.text_required',
    'bot.app.already_member',
    'bot.app.active_exists',
    'bot.app.repeat_too_early',
    'bot.app.status',
    'bot.app.submitted',
    'bot.app.status.pending',
    'bot.app.status.approved_waiting',
    'bot.app.status.rejected',
    'bot.app.status.closed',
    'bot.app.notification',
    'bot.app.card',
    'bot.app.queue.active',
    'bot.app.queue.history',
    'bot.app.empty_active',
    'bot.app.empty_history',
    'bot.app.list_item',
    'bot.btn.approve',
    'bot.btn.reject',
    'bot.btn.open_application',
    'bot.btn.prev',
    'bot.btn.next',
    'bot.app.not_found',
    'bot.app.decision_already',
    'bot.app.decision_done',
    'bot.app.approved_user',
    'bot.app.rejected_user',
    'bot.app.ask_reason',
    'bot.app.reason_required',
    'welcome'
);

DELETE FROM template WHERE key IN (
    'bot.start.visitor',
    'bot.menu.apply',
    'bot.menu.applications',
    'bot.app.ask_text',
    'bot.app.text_required',
    'bot.app.already_member',
    'bot.app.active_exists',
    'bot.app.repeat_too_early',
    'bot.app.status',
    'bot.app.submitted',
    'bot.app.status.pending',
    'bot.app.status.approved_waiting',
    'bot.app.status.rejected',
    'bot.app.status.closed',
    'bot.app.notification',
    'bot.app.card',
    'bot.app.queue.active',
    'bot.app.queue.history',
    'bot.app.empty_active',
    'bot.app.empty_history',
    'bot.app.list_item',
    'bot.btn.approve',
    'bot.btn.reject',
    'bot.btn.open_application',
    'bot.btn.prev',
    'bot.btn.next',
    'bot.app.not_found',
    'bot.app.decision_already',
    'bot.app.decision_done',
    'bot.app.approved_user',
    'bot.app.rejected_user',
    'bot.app.ask_reason',
    'bot.app.reason_required',
    'welcome'
);

DELETE FROM setting WHERE key IN (
    'application.notification_recipients',
    'application.resubmission_delay_seconds'
);

ALTER TABLE dialog_state DROP COLUMN application_id;

DROP TRIGGER application_decision_no_delete;
DROP TRIGGER application_decision_no_update;
DROP TRIGGER application_no_rewrite;
DROP TABLE application_decision;
DROP INDEX application_one_active;
DROP TABLE application;
