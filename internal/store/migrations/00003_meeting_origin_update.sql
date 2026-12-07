-- +goose Up
ALTER TABLE meeting ADD COLUMN origin_update_id INTEGER;
CREATE UNIQUE INDEX meeting_origin_update ON meeting(origin_update_id) WHERE origin_update_id IS NOT NULL;

-- +goose Down
DROP INDEX meeting_origin_update;
ALTER TABLE meeting DROP COLUMN origin_update_id;
