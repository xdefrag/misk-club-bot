-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('persona.infant-jesus.name', '[]', 'Имя персоны Младенец Иисус'),
    ('persona.infant-jesus.alt', '[]', 'Описание персоны Младенец Иисус');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('persona.infant-jesus.name', 1, 'Младенец Иисус', 'system', unixepoch(), 1),
    ('persona.infant-jesus.alt', 1, 'Младенец Иисус в короне благословляет', 'system', unixepoch(), 1);

-- +goose Down
SELECT 1;
