-- +goose Up
INSERT INTO template (key, allowed_vars, description) VALUES
    ('site.miniapp.me.owner', '[]', 'Статус владельца чата или канала в «Моё»'),
    ('site.miniapp.me.admin', '[]', 'Статус администратора чата или канала в «Моё»');

INSERT INTO template_version (template_key, version, text, author, created_at, is_active) VALUES
    ('site.miniapp.me.owner', 1, 'Вы владелец клуба.', 'system', unixepoch(), 1),
    ('site.miniapp.me.admin', 1, 'Вы администратор клуба.', 'system', unixepoch(), 1);

-- +goose Down
DELETE FROM template_version WHERE template_key IN ('site.miniapp.me.owner', 'site.miniapp.me.admin');
DELETE FROM template WHERE key IN ('site.miniapp.me.owner', 'site.miniapp.me.admin');
