-- +goose Up
ALTER TABLE audit_logs ADD COLUMN chain_seq bigserial;
CREATE UNIQUE INDEX audit_logs_chain_seq_key ON audit_logs (chain_seq);
GRANT USAGE, SELECT ON SEQUENCE audit_logs_chain_seq_seq TO peopleos_app;

-- +goose Down
REVOKE ALL ON SEQUENCE audit_logs_chain_seq_seq FROM peopleos_app;
DROP INDEX audit_logs_chain_seq_key;
ALTER TABLE audit_logs DROP COLUMN chain_seq;
