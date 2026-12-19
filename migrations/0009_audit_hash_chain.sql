-- +goose Up
ALTER TABLE audit_logs ADD COLUMN prev_hash text;
ALTER TABLE audit_logs ADD COLUMN entry_hash text;

CREATE INDEX audit_logs_tenant_chain_idx ON audit_logs (tenant_id, occurred_at, id) WHERE entry_hash IS NOT NULL;

-- +goose Down
DROP INDEX audit_logs_tenant_chain_idx;
ALTER TABLE audit_logs DROP COLUMN entry_hash;
ALTER TABLE audit_logs DROP COLUMN prev_hash;
