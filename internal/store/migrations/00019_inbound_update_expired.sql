-- +goose Up
-- Статус expired конечный: такие обновления не повторяются после перезапуска.
DROP TRIGGER inbound_update_no_delete;
ALTER TABLE inbound_update RENAME TO inbound_update_old;
CREATE TABLE inbound_update (
    update_id   INTEGER PRIMARY KEY,
    received_at INTEGER NOT NULL,
    type        TEXT NOT NULL,
    payload     TEXT NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('new', 'done', 'failed', 'expired')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    error_id    INTEGER
);
INSERT INTO inbound_update (update_id, received_at, type, payload, status, attempts, error_id)
SELECT update_id, received_at, type, payload, status, attempts, error_id FROM inbound_update_old;
DROP TABLE inbound_update_old;

-- +goose StatementBegin
CREATE TRIGGER inbound_update_no_delete
BEFORE DELETE ON inbound_update
BEGIN
    SELECT RAISE(ABORT, 'inbound_update is append-only');
END;
-- +goose StatementEnd
