-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('bot.survey.results', '["Rating", "Attendees", "Topics", "Comments"]', 'Итоги анкеты для администратора');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('bot.survey.results', 1, 'Отметок «Буду»: {{.Attendees}}
Средняя оценка: {{.Rating}} из 10

Голоса по темам:
{{.Topics}}{{if .Comments}}

Комментарии:
{{.Comments}}{{end}}', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
