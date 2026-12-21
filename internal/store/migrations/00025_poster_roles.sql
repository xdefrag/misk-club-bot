-- +goose Up
ALTER TABLE poster_asset ADD COLUMN role TEXT NOT NULL DEFAULT 'both'
    CHECK (role IN ('both', 'site', 'telegram'));
ALTER TABLE poster_asset ADD COLUMN width INTEGER NOT NULL DEFAULT 0;
ALTER TABLE poster_asset ADD COLUMN height INTEGER NOT NULL DEFAULT 0;
ALTER TABLE poster_asset ADD COLUMN render_key TEXT NOT NULL DEFAULT '';

UPDATE poster_asset SET role = 'telegram' WHERE source = 'placeholder';

DROP INDEX poster_asset_current;
CREATE UNIQUE INDEX poster_asset_current ON poster_asset(meeting_id, role) WHERE is_current = 1;

-- +goose Down
UPDATE poster_asset
SET is_current = 0
WHERE is_current = 1 AND EXISTS (
    SELECT 1 FROM poster_asset chosen
    WHERE chosen.meeting_id = poster_asset.meeting_id
      AND chosen.is_current = 1
      AND CASE chosen.role
              WHEN 'both' THEN 0
              WHEN 'site' THEN 1
              ELSE 2
          END < CASE poster_asset.role
                    WHEN 'both' THEN 0
                    WHEN 'site' THEN 1
                    ELSE 2
                END
);

DROP INDEX poster_asset_current;
CREATE UNIQUE INDEX poster_asset_current ON poster_asset(meeting_id) WHERE is_current = 1;
