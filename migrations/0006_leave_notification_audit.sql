-- +goose Up
CREATE TYPE leave_transaction_reason AS ENUM ('grant', 'approval', 'reversal', 'adjustment');

CREATE TABLE leave_types (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    name text NOT NULL,
    annual_days numeric(5,2) NOT NULL CHECK (annual_days >= 0),
    deleted_at timestamptz,
    CONSTRAINT leave_types_tenant_id_id_key UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX leave_types_tenant_name_key ON leave_types (tenant_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE leave_balances (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    leave_type_id uuid NOT NULL,
    year integer NOT NULL,
    remaining numeric(5,2) NOT NULL CHECK (remaining >= 0),
    version integer NOT NULL DEFAULT 0,
    CONSTRAINT leave_balances_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT leave_balances_employee_type_year_key UNIQUE (employee_id, leave_type_id, year),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, leave_type_id) REFERENCES leave_types (tenant_id, id)
);

CREATE TABLE leave_transactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    balance_id uuid NOT NULL REFERENCES leave_balances(id),
    delta_days numeric(5,2) NOT NULL CHECK (delta_days <> 0),
    reason leave_transaction_reason NOT NULL,
    instance_id uuid,
    idempotency_key text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, instance_id) REFERENCES workflow_instances (tenant_id, id)
);

CREATE TABLE notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    kind text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}',
    read_at timestamptz,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id)
);
CREATE INDEX notifications_tenant_user_created_idx ON notifications (tenant_id, user_id, created_at DESC);

CREATE TABLE audit_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_user_id uuid,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid,
    before_value jsonb,
    after_value jsonb,
    request_id text,
    ip inet
);
CREATE INDEX audit_logs_tenant_occurred_idx ON audit_logs (tenant_id, occurred_at DESC);

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'peopleos_app') THEN
        CREATE ROLE peopleos_app LOGIN PASSWORD 'peopleos_dev';
    END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO peopleos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO peopleos_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO peopleos_app;
REVOKE UPDATE, DELETE ON audit_logs FROM peopleos_app;
REVOKE UPDATE, DELETE ON leave_transactions FROM peopleos_app;
GRANT SELECT, INSERT ON audit_logs TO peopleos_app;
GRANT SELECT, INSERT ON leave_transactions TO peopleos_app;

-- +goose Down
REVOKE ALL ON audit_logs FROM peopleos_app;
REVOKE ALL ON leave_transactions FROM peopleos_app;
DROP TABLE audit_logs;
DROP TABLE notifications;
DROP TABLE leave_transactions;
DROP TABLE leave_balances;
DROP TABLE leave_types;
DROP TYPE leave_transaction_reason;
