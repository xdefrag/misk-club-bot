-- Ссылка под превью архива на главной: «Все 025 →». Число и стрелку выводит
-- шаблон, текст ссылки — только слово.
-- +goose Up
UPDATE template_version
SET is_active = 0
WHERE template_key = 'site.archive_link_text' AND is_active = 1;

INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
SELECT 'site.archive_link_text', MAX(version) + 1, 'Все', 'system', unixepoch(), 1
FROM template_version
WHERE template_key = 'site.archive_link_text';

-- +goose Down
UPDATE template_version
SET is_active = 0
WHERE template_key = 'site.archive_link_text' AND is_active = 1;

UPDATE template_version
SET is_active = 1
WHERE template_key = 'site.archive_link_text'
  AND version = (
      SELECT MAX(version) - 1 FROM template_version WHERE template_key = 'site.archive_link_text'
  );
