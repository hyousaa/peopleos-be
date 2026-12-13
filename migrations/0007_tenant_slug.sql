-- +goose Up
ALTER TABLE tenants ADD COLUMN slug text;

UPDATE tenants
SET slug = lower(regexp_replace(name, '[^a-zA-Z0-9]+', '-', 'g'))
WHERE slug IS NULL;

CREATE UNIQUE INDEX tenants_slug_key ON tenants (lower(slug)) WHERE slug IS NOT NULL;

-- +goose Down
DROP INDEX tenants_slug_key;
ALTER TABLE tenants DROP COLUMN slug;
