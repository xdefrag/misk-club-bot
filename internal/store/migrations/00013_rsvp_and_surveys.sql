-- +goose Up
CREATE TABLE rsvp_round (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id  INTEGER NOT NULL REFERENCES meeting(id),
    starts_at   INTEGER NOT NULL,
    local_date  TEXT NOT NULL,
    local_time  TEXT NOT NULL,
    tz          TEXT NOT NULL,
    place       TEXT NOT NULL,
    publish_at  INTEGER NOT NULL,
    deadline_at INTEGER NOT NULL,
    state       TEXT NOT NULL CHECK (state IN ('scheduled', 'open', 'closed', 'stopped', 'skipped')),
    end_reason  TEXT NOT NULL DEFAULT '',
    poll_id     TEXT NOT NULL DEFAULT '',
    chat_id     INTEGER NOT NULL DEFAULT 0,
    message_id  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    CHECK (deadline_at > publish_at)
);

-- У встречи не более одного текущего запланированного или открытого раунда.
-- История остановленных раундов сохраняется при переносах и отменах.
CREATE UNIQUE INDEX rsvp_round_current ON rsvp_round(meeting_id)
WHERE state IN ('scheduled', 'open');

CREATE TABLE scheduled_action (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id INTEGER NOT NULL REFERENCES meeting(id),
    round_id   INTEGER REFERENCES rsvp_round(id),
    kind       TEXT NOT NULL CHECK (kind IN ('rsvp_publish', 'rsvp_close')),
    run_at     INTEGER NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('scheduled', 'running', 'done', 'skipped', 'cancelled', 'needs_attention')),
    attempts   INTEGER NOT NULL DEFAULT 0,
    error_id   INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (round_id, kind)
);

CREATE INDEX scheduled_action_due ON scheduled_action(state, run_at);

CREATE TABLE attendance_mark (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    round_id   INTEGER NOT NULL REFERENCES rsvp_round(id),
    user_tg_id INTEGER NOT NULL REFERENCES club_user(tg_id),
    state      TEXT NOT NULL CHECK (state IN ('yes', 'no', 'withdrawn', 'removed_by_admin')),
    source     TEXT NOT NULL CHECK (source IN ('poll', 'admin')),
    updated_at INTEGER NOT NULL,
    UNIQUE (round_id, user_tg_id)
);

CREATE TABLE attendance_history (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    round_id       INTEGER NOT NULL REFERENCES rsvp_round(id),
    user_tg_id     INTEGER NOT NULL REFERENCES club_user(tg_id),
    previous_state TEXT NOT NULL DEFAULT '',
    new_state      TEXT NOT NULL,
    action         TEXT NOT NULL CHECK (action IN ('vote', 'change', 'withdraw', 'remove_admin')),
    actor_type     TEXT NOT NULL CHECK (actor_type IN ('member', 'admin', 'system')),
    actor_tg_id    INTEGER NOT NULL DEFAULT 0,
    actor_name     TEXT NOT NULL DEFAULT '',
    update_id      INTEGER,
    at             INTEGER NOT NULL
);

-- Один Telegram update не добавляет вторую запись истории при повторной доставке.
CREATE UNIQUE INDEX attendance_history_update ON attendance_history(update_id)
WHERE update_id IS NOT NULL;

CREATE TABLE feedback_survey (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    meeting_id     INTEGER NOT NULL REFERENCES meeting(id),
    state          TEXT NOT NULL CHECK (state IN ('open', 'closed')),
    created_by     INTEGER NOT NULL,
    created_at     INTEGER NOT NULL,
    opened_at      INTEGER NOT NULL,
    closed_at      INTEGER,
    close_reason   TEXT NOT NULL DEFAULT '',
    tg_chat_id     INTEGER NOT NULL DEFAULT 0,
    tg_message_id  INTEGER NOT NULL DEFAULT 0
);

-- Одновременно открыт не более чем один послевстречный опрос клуба.
CREATE UNIQUE INDEX feedback_survey_one_open ON feedback_survey(state)
WHERE state = 'open';

CREATE TABLE survey_question (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    survey_id  INTEGER NOT NULL REFERENCES feedback_survey(id),
    position   INTEGER NOT NULL,
    type       TEXT NOT NULL CHECK (type IN ('topics', 'rating', 'comment')),
    text       TEXT NOT NULL,
    min_rating INTEGER,
    max_rating INTEGER,
    required   INTEGER NOT NULL DEFAULT 1 CHECK (required IN (0, 1)),
    UNIQUE (survey_id, position),
    CHECK (
        (type = 'rating' AND min_rating BETWEEN 1 AND 10 AND max_rating BETWEEN 1 AND 10 AND min_rating <= max_rating)
        OR (type IN ('topics', 'comment') AND min_rating IS NULL AND max_rating IS NULL)
    )
);

CREATE TABLE survey_option (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    question_id INTEGER NOT NULL REFERENCES survey_question(id),
    position    INTEGER NOT NULL,
    topic_id    INTEGER REFERENCES meeting_topic(id),
    text        TEXT NOT NULL,
    UNIQUE (question_id, position)
);

CREATE TABLE survey_response (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    survey_id    INTEGER NOT NULL REFERENCES feedback_survey(id),
    user_tg_id   INTEGER NOT NULL REFERENCES club_user(tg_id),
    rating       INTEGER CHECK (rating BETWEEN 1 AND 10),
    comment      TEXT NOT NULL DEFAULT '',
    submitted_at INTEGER NOT NULL,
    UNIQUE (survey_id, user_tg_id)
);

CREATE TABLE response_option (
    response_id INTEGER NOT NULL REFERENCES survey_response(id),
    option_id   INTEGER NOT NULL REFERENCES survey_option(id),
    PRIMARY KEY (response_id, option_id)
);

-- Вариант темы должен принадлежать той же анкете, что и ответ.
-- +goose StatementBegin
CREATE TRIGGER response_option_matches_survey
BEFORE INSERT ON response_option
WHEN (SELECT q.survey_id FROM survey_option o JOIN survey_question q ON q.id = o.question_id WHERE o.id = NEW.option_id)
     IS NOT (SELECT survey_id FROM survey_response WHERE id = NEW.response_id)
BEGIN
    SELECT RAISE(ABORT, 'response option belongs to another survey');
END;
-- +goose StatementEnd

-- История отметок неизменяема.
-- +goose StatementBegin
CREATE TRIGGER attendance_history_no_update
BEFORE UPDATE ON attendance_history
BEGIN
    SELECT RAISE(ABORT, 'attendance_history is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER attendance_history_no_delete
BEFORE DELETE ON attendance_history
BEGIN
    SELECT RAISE(ABORT, 'attendance_history is append-only');
END;
-- +goose StatementEnd

-- Вопросы и варианты — снимок анкеты и не меняются после запуска.
-- +goose StatementBegin
CREATE TRIGGER survey_question_no_update
BEFORE UPDATE ON survey_question
BEGIN
    SELECT RAISE(ABORT, 'survey_question is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER survey_question_no_delete
BEFORE DELETE ON survey_question
BEGIN
    SELECT RAISE(ABORT, 'survey_question is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER survey_option_no_update
BEFORE UPDATE ON survey_option
BEGIN
    SELECT RAISE(ABORT, 'survey_option is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER survey_option_no_delete
BEFORE DELETE ON survey_option
BEGIN
    SELECT RAISE(ABORT, 'survey_option is append-only');
END;
-- +goose StatementEnd

-- Принятый ответ и выбранные темы неизменяемы.
-- +goose StatementBegin
CREATE TRIGGER survey_response_no_update
BEFORE UPDATE ON survey_response
BEGIN
    SELECT RAISE(ABORT, 'survey_response is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER survey_response_no_delete
BEFORE DELETE ON survey_response
BEGIN
    SELECT RAISE(ABORT, 'survey_response is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER response_option_no_update
BEFORE UPDATE ON response_option
BEGIN
    SELECT RAISE(ABORT, 'response_option is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER response_option_no_delete
BEFORE DELETE ON response_option
BEGIN
    SELECT RAISE(ABORT, 'response_option is append-only');
END;
-- +goose StatementEnd

INSERT INTO setting (key, value, updated_at) VALUES
    ('rsvp.lead_seconds', '129600', unixepoch()),
    ('rsvp.deadline_seconds', '3600', unixepoch()),
    ('errors.notification_recipients', '[]', unixepoch());

INSERT INTO template (key, allowed_vars, description) VALUES
    ('rsvp.poll.question', '["Date","Time","Place"]', 'Вопрос опроса «Буду / Не буду»'),
    ('rsvp.poll.yes', '[]', 'Вариант «Буду»'),
    ('rsvp.poll.no', '[]', 'Вариант «Не буду»'),
    ('bot.btn.rsvp', '[]', 'Кнопка отметок участия'),
    ('bot.rsvp.list', '["Date","Count"]', 'Заголовок списка отметок «Буду»'),
    ('bot.rsvp.list_item', '["Name","Username"]', 'Строка списка отметок «Буду»'),
    ('bot.rsvp.empty', '[]', 'Актуальных отметок «Буду» нет'),
    ('bot.rsvp.confirm', '["Name"]', 'Подтверждение снятия отметки'),
    ('bot.rsvp.removed', '["Name"]', 'Отметка снята'),
    ('bot.rsvp.not_found', '[]', 'Раунд отметок не найден'),
    ('bot.rsvp.remove_denied', '[]', 'Снять можно только актуальную отметку «Буду»'),
    ('bot.menu.surveys', '[]', 'Кнопка опросов после встреч'),
    ('bot.survey.menu', '[]', 'Меню прошедших встреч для анкеты'),
    ('bot.survey.empty', '[]', 'Прошедших встреч нет'),
    ('bot.survey.meeting_item', '["Date","Topics"]', 'Строка прошедшей встречи'),
    ('bot.survey.already_open', '[]', 'Для встречи уже открыта анкета'),
    ('bot.survey.no_topics', '[]', 'У встречи нет тем'),
    ('bot.survey.launched', '["SurveyID"]', 'Анкета запущена'),
    ('bot.survey.launch_failed', '[]', 'Сообщение с анкетой не отправлено'),
    ('bot.survey.not_found', '[]', 'Анкета не найдена'),
    ('bot.survey.list_heading', '[]', 'Заголовок списка анкет'),
    ('bot.survey.list_item', '["ID","Date","Count"]', 'Строка списка анкет'),
    ('bot.survey.empty_list', '[]', 'Анкет пока нет'),
    ('bot.survey.card', '["ID","Date","Status","Count"]', 'Карточка анкеты'),
    ('bot.survey.responses_heading', '["ID","Count"]', 'Заголовок ответов анкеты'),
    ('bot.survey.responses_empty', '[]', 'Ответов пока нет'),
    ('bot.survey.response_item', '["Name","Date"]', 'Строка ответа'),
    ('bot.survey.response_card', '["ID","Name","Date","Topics","Rating","Comment"]', 'Карточка ответа'),
    ('bot.survey.status.open', '[]', 'Статус открытой анкеты'),
    ('bot.survey.status.closed', '[]', 'Статус закрытой анкеты'),
    ('bot.btn.survey_responses', '[]', 'Кнопка списка анкет и ответов'),
    ('survey.chat.message', '["Date"]', 'Сообщение в чате со ссылкой на анкету'),
    ('survey.chat.button', '[]', 'Кнопка открытия анкеты'),
    ('error.notification', '["Operation","Message","Context"]', 'Уведомление администраторам о сбое'),
    ('site.miniapp.survey.title', '[]', 'Заголовок страницы анкеты'),
    ('site.miniapp.survey.heading', '[]', 'Заголовок анкеты'),
    ('site.miniapp.survey.checking', '[]', 'Загрузка анкеты'),
    ('site.miniapp.survey.telegram_required', '[]', 'Анкета требует Telegram'),
    ('site.miniapp.survey.expired', '[]', 'Данные авторизации анкеты устарели'),
    ('site.miniapp.survey.error', '[]', 'Ошибка загрузки анкеты'),
    ('site.miniapp.survey.closed', '[]', 'Анкета закрыта'),
    ('site.miniapp.survey.accepted', '[]', 'Ответ уже принят'),
    ('site.miniapp.survey.member_required', '[]', 'Анкета доступна участникам'),
    ('site.miniapp.survey.topics_label', '[]', 'Подпись выбора тем'),
    ('site.miniapp.survey.rating_label', '[]', 'Подпись оценки'),
    ('site.miniapp.survey.comment_label', '[]', 'Подпись комментария'),
    ('site.miniapp.survey.submit', '[]', 'Кнопка отправки анкеты'),
    ('site.miniapp.survey.sending', '[]', 'Отправка анкеты'),
    ('site.miniapp.survey.validation_topics', '[]', 'Ошибка выбора тем'),
    ('site.miniapp.survey.validation_rating', '[]', 'Ошибка оценки'),
    ('site.miniapp.survey.summary_title', '[]', 'Заголовок обезличенной сводки'),
    ('site.miniapp.survey.summary_topics', '[]', 'Подпись сводки по темам'),
    ('site.miniapp.survey.summary_rating', '["Rating"]', 'Средняя оценка'),
    ('site.miniapp.survey.summary_locked', '[]', 'Сводка ещё закрыта'),
    ('site.miniapp.me.rsvp_meeting', '["Date","Time"]', 'Встреча в блоке отметок'),
    ('site.miniapp.me.rsvp_state_yes', '[]', 'Выбор «Буду»'),
    ('site.miniapp.me.rsvp_state_no', '[]', 'Выбор «Не буду»'),
    ('site.miniapp.me.rsvp_state_none', '[]', 'Выбор отсутствует'),
    ('site.miniapp.me.rsvp_state_withdrawn', '[]', 'Голос отозван'),
    ('site.miniapp.me.rsvp_state_removed', '[]', 'Отметка снята администратором'),
    ('site.miniapp.me.survey_open', '[]', 'Открытая анкета в разделе «Моё»'),
    ('site.miniapp.me.survey_link', '[]', 'Ссылка на анкету'),
    ('site.miniapp.me.summary_available', '[]', 'Итоги анкеты доступны'),
    ('site.miniapp.me.summary_locked', '[]', 'Итоги анкеты ещё закрыты');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('rsvp.poll.question', 1, 'Я {{.Date}} в {{.Time}} в {{.Place}}', 'system', unixepoch(), 1),
    ('rsvp.poll.yes', 1, 'Буду', 'system', unixepoch(), 1),
    ('rsvp.poll.no', 1, 'Не буду', 'system', unixepoch(), 1),
    ('bot.btn.rsvp', 1, 'Отметки участия', 'system', unixepoch(), 1),
    ('bot.rsvp.list', 1, 'Отметки «Буду» на {{.Date}}: {{.Count}}', 'system', unixepoch(), 1),
    ('bot.rsvp.list_item', 1, '{{.Name}}{{if .Username}} (@{{.Username}}){{end}}', 'system', unixepoch(), 1),
    ('bot.rsvp.empty', 1, 'Актуальных отметок «Буду» нет.', 'system', unixepoch(), 1),
    ('bot.rsvp.confirm', 1, 'Снять отметку «Буду» у {{.Name}}? Прежний выбор останется в истории.', 'system', unixepoch(), 1),
    ('bot.rsvp.removed', 1, 'Отметка «Буду» снята у {{.Name}}.', 'system', unixepoch(), 1),
    ('bot.rsvp.not_found', 1, 'Раунд отметок не найден.', 'system', unixepoch(), 1),
    ('bot.rsvp.remove_denied', 1, 'Снять можно только актуальную отметку «Буду».', 'system', unixepoch(), 1),
    ('bot.menu.surveys', 1, 'Опросы', 'system', unixepoch(), 1),
    ('bot.survey.menu', 1, 'Прошедшие встречи. Выберите встречу, чтобы запустить анкету.', 'system', unixepoch(), 1),
    ('bot.survey.empty', 1, 'Прошедших встреч нет.', 'system', unixepoch(), 1),
    ('bot.survey.meeting_item', 1, '{{.Date}} · {{.Topics}}', 'system', unixepoch(), 1),
    ('bot.survey.already_open', 1, 'Для этой встречи уже открыта анкета.', 'system', unixepoch(), 1),
    ('bot.survey.no_topics', 1, 'У встречи нет тем — анкету запустить нельзя.', 'system', unixepoch(), 1),
    ('bot.survey.launched', 1, 'Анкета #{{.SurveyID}} запущена, предыдущая открытая анкета закрыта.', 'system', unixepoch(), 1),
    ('bot.survey.launch_failed', 1, 'Не удалось отправить сообщение с анкетой. Анкета закрыта, попробуйте снова.', 'system', unixepoch(), 1),
    ('bot.survey.not_found', 1, 'Анкета не найдена.', 'system', unixepoch(), 1),
    ('bot.survey.list_heading', 1, 'Анкеты после встреч:', 'system', unixepoch(), 1),
    ('bot.survey.list_item', 1, '#{{.ID}} · {{.Date}} · ответов: {{.Count}}', 'system', unixepoch(), 1),
    ('bot.survey.empty_list', 1, 'Анкет пока нет.', 'system', unixepoch(), 1),
    ('bot.survey.card', 1, 'Анкета #{{.ID}}
Встреча: {{.Date}}
Статус: {{.Status}}
Ответов: {{.Count}}', 'system', unixepoch(), 1),
    ('bot.survey.responses_heading', 1, 'Ответы анкеты #{{.ID}} ({{.Count}}):', 'system', unixepoch(), 1),
    ('bot.survey.responses_empty', 1, 'Ответов пока нет.', 'system', unixepoch(), 1),
    ('bot.survey.response_item', 1, '{{.Name}} — {{.Date}}', 'system', unixepoch(), 1),
    ('bot.survey.response_card', 1, 'Ответ #{{.ID}}
Участник: {{.Name}}
Дата: {{.Date}}

Темы:
{{.Topics}}

Оценка: {{.Rating}}

Комментарий:
{{.Comment}}', 'system', unixepoch(), 1),
    ('bot.survey.status.open', 1, 'открыта', 'system', unixepoch(), 1),
    ('bot.survey.status.closed', 1, 'закрыта', 'system', unixepoch(), 1),
    ('bot.btn.survey_responses', 1, 'Ответы на анкеты', 'system', unixepoch(), 1),
    ('survey.chat.message', 1, 'Анкета после встречи {{.Date}}. Откройте её в Mini App и поделитесь впечатлениями.', 'system', unixepoch(), 1),
    ('survey.chat.button', 1, 'Открыть анкету', 'system', unixepoch(), 1),
    ('error.notification', 1, 'Сбой операции {{.Operation}}: {{.Message}}', 'system', unixepoch(), 1),
    ('site.miniapp.survey.title', 1, 'Анкета — Институт Мискатоник', 'system', unixepoch(), 1),
    ('site.miniapp.survey.heading', 1, 'Анкета после встречи', 'system', unixepoch(), 1),
    ('site.miniapp.survey.checking', 1, 'Загружаем анкету…', 'system', unixepoch(), 1),
    ('site.miniapp.survey.telegram_required', 1, 'Откройте анкету через Telegram.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.expired', 1, 'Данные авторизации устарели. Откройте анкету заново из Telegram.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.error', 1, 'Не удалось загрузить анкету.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.closed', 1, 'Анкета закрыта. Спасибо всем, кто ответил.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.accepted', 1, 'Спасибо! Ваш ответ принят.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.member_required', 1, 'Анкета доступна участникам клуба.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.topics_label', 1, 'Интересные темы', 'system', unixepoch(), 1),
    ('site.miniapp.survey.rating_label', 1, 'Оценка встречи (1–10)', 'system', unixepoch(), 1),
    ('site.miniapp.survey.comment_label', 1, 'Комментарий или предложение', 'system', unixepoch(), 1),
    ('site.miniapp.survey.submit', 1, 'Отправить', 'system', unixepoch(), 1),
    ('site.miniapp.survey.sending', 1, 'Отправляем…', 'system', unixepoch(), 1),
    ('site.miniapp.survey.validation_topics', 1, 'Выберите хотя бы одну тему.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.validation_rating', 1, 'Поставьте оценку от 1 до 10.', 'system', unixepoch(), 1),
    ('site.miniapp.survey.summary_title', 1, 'Обезличенные итоги', 'system', unixepoch(), 1),
    ('site.miniapp.survey.summary_topics', 1, 'Выбор тем', 'system', unixepoch(), 1),
    ('site.miniapp.survey.summary_rating', 1, 'Средняя оценка: {{.Rating}}', 'system', unixepoch(), 1),
    ('site.miniapp.survey.summary_locked', 1, 'Итоги откроются, когда ответит достаточно участников.', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_meeting', 1, '{{.Date}} в {{.Time}}', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_yes', 1, 'Ваш выбор: Буду', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_no', 1, 'Ваш выбор: Не буду', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_none', 1, 'Вы ещё не отвечали.', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_withdrawn', 1, 'Ваш голос отозван.', 'system', unixepoch(), 1),
    ('site.miniapp.me.rsvp_state_removed', 1, 'Отметка снята администратором.', 'system', unixepoch(), 1),
    ('site.miniapp.me.survey_open', 1, 'Открыта анкета после встречи.', 'system', unixepoch(), 1),
    ('site.miniapp.me.survey_link', 1, 'Открыть анкету', 'system', unixepoch(), 1),
    ('site.miniapp.me.summary_available', 1, 'Обезличенные итоги анкеты доступны.', 'system', unixepoch(), 1),
    ('site.miniapp.me.summary_locked', 1, 'Итоги анкеты откроются после порога ответов.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key IN (
    'rsvp.poll.question', 'rsvp.poll.yes', 'rsvp.poll.no',
    'bot.btn.rsvp', 'bot.rsvp.list', 'bot.rsvp.list_item', 'bot.rsvp.empty',
    'bot.rsvp.confirm', 'bot.rsvp.removed', 'bot.rsvp.not_found', 'bot.rsvp.remove_denied',
    'bot.menu.surveys', 'bot.survey.menu', 'bot.survey.empty', 'bot.survey.meeting_item',
    'bot.survey.already_open', 'bot.survey.no_topics', 'bot.survey.launched',
    'bot.survey.launch_failed', 'bot.survey.not_found', 'bot.survey.list_heading',
    'bot.survey.list_item', 'bot.survey.empty_list', 'bot.survey.card',
    'bot.survey.responses_heading', 'bot.survey.responses_empty', 'bot.survey.response_item',
    'bot.survey.response_card', 'bot.survey.status.open', 'bot.survey.status.closed',
    'bot.btn.survey_responses',
    'survey.chat.message', 'survey.chat.button', 'error.notification',
    'site.miniapp.survey.title', 'site.miniapp.survey.heading', 'site.miniapp.survey.checking',
    'site.miniapp.survey.telegram_required', 'site.miniapp.survey.expired', 'site.miniapp.survey.error',
    'site.miniapp.survey.closed', 'site.miniapp.survey.accepted', 'site.miniapp.survey.member_required',
    'site.miniapp.survey.topics_label', 'site.miniapp.survey.rating_label', 'site.miniapp.survey.comment_label',
    'site.miniapp.survey.submit', 'site.miniapp.survey.sending', 'site.miniapp.survey.validation_topics',
    'site.miniapp.survey.validation_rating', 'site.miniapp.survey.summary_title',
    'site.miniapp.survey.summary_topics', 'site.miniapp.survey.summary_rating',
    'site.miniapp.survey.summary_locked', 'site.miniapp.me.rsvp_meeting',
    'site.miniapp.me.rsvp_state_yes', 'site.miniapp.me.rsvp_state_no', 'site.miniapp.me.rsvp_state_none',
    'site.miniapp.me.rsvp_state_withdrawn', 'site.miniapp.me.rsvp_state_removed',
    'site.miniapp.me.survey_open', 'site.miniapp.me.survey_link',
    'site.miniapp.me.summary_available', 'site.miniapp.me.summary_locked'
);

DELETE FROM template WHERE key IN (
    'rsvp.poll.question', 'rsvp.poll.yes', 'rsvp.poll.no',
    'bot.btn.rsvp', 'bot.rsvp.list', 'bot.rsvp.list_item', 'bot.rsvp.empty',
    'bot.rsvp.confirm', 'bot.rsvp.removed', 'bot.rsvp.not_found', 'bot.rsvp.remove_denied',
    'bot.menu.surveys', 'bot.survey.menu', 'bot.survey.empty', 'bot.survey.meeting_item',
    'bot.survey.already_open', 'bot.survey.no_topics', 'bot.survey.launched',
    'bot.survey.launch_failed', 'bot.survey.not_found', 'bot.survey.list_heading',
    'bot.survey.list_item', 'bot.survey.empty_list', 'bot.survey.card',
    'bot.survey.responses_heading', 'bot.survey.responses_empty', 'bot.survey.response_item',
    'bot.survey.response_card', 'bot.survey.status.open', 'bot.survey.status.closed',
    'bot.btn.survey_responses',
    'survey.chat.message', 'survey.chat.button', 'error.notification',
    'site.miniapp.survey.title', 'site.miniapp.survey.heading', 'site.miniapp.survey.checking',
    'site.miniapp.survey.telegram_required', 'site.miniapp.survey.expired', 'site.miniapp.survey.error',
    'site.miniapp.survey.closed', 'site.miniapp.survey.accepted', 'site.miniapp.survey.member_required',
    'site.miniapp.survey.topics_label', 'site.miniapp.survey.rating_label', 'site.miniapp.survey.comment_label',
    'site.miniapp.survey.submit', 'site.miniapp.survey.sending', 'site.miniapp.survey.validation_topics',
    'site.miniapp.survey.validation_rating', 'site.miniapp.survey.summary_title',
    'site.miniapp.survey.summary_topics', 'site.miniapp.survey.summary_rating',
    'site.miniapp.survey.summary_locked', 'site.miniapp.me.rsvp_meeting',
    'site.miniapp.me.rsvp_state_yes', 'site.miniapp.me.rsvp_state_no', 'site.miniapp.me.rsvp_state_none',
    'site.miniapp.me.rsvp_state_withdrawn', 'site.miniapp.me.rsvp_state_removed',
    'site.miniapp.me.survey_open', 'site.miniapp.me.survey_link',
    'site.miniapp.me.summary_available', 'site.miniapp.me.summary_locked'
);

DELETE FROM setting WHERE key IN ('rsvp.lead_seconds', 'rsvp.deadline_seconds', 'errors.notification_recipients');

DROP TRIGGER response_option_no_delete;
DROP TRIGGER response_option_no_update;
DROP TRIGGER survey_response_no_delete;
DROP TRIGGER survey_response_no_update;
DROP TRIGGER survey_option_no_delete;
DROP TRIGGER survey_option_no_update;
DROP TRIGGER survey_question_no_delete;
DROP TRIGGER survey_question_no_update;
DROP TRIGGER attendance_history_no_delete;
DROP TRIGGER attendance_history_no_update;
DROP TRIGGER response_option_matches_survey;
DROP TABLE response_option;
DROP TABLE survey_response;
DROP TABLE survey_option;
DROP TABLE survey_question;
DROP INDEX feedback_survey_one_open;
DROP TABLE feedback_survey;
DROP INDEX attendance_history_update;
DROP TABLE attendance_history;
DROP TABLE attendance_mark;
DROP INDEX scheduled_action_due;
DROP TABLE scheduled_action;
DROP INDEX rsvp_round_current;
DROP TABLE rsvp_round;
