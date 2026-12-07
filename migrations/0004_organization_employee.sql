-- +goose Up
CREATE TYPE employee_status AS ENUM ('pending_activation', 'active', 'inactive', 'terminated');

CREATE TABLE departments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    name text NOT NULL,
    parent_id uuid,
    deleted_at timestamptz,
    CONSTRAINT departments_tenant_id_id_key UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, parent_id) REFERENCES departments (tenant_id, id)
);
CREATE UNIQUE INDEX departments_tenant_name_key ON departments (tenant_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE positions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    title text NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT positions_tenant_id_id_key UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX positions_tenant_title_key ON positions (tenant_id, lower(title)) WHERE deleted_at IS NULL;

CREATE TABLE employees (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    employee_number text NOT NULL,
    work_email text NOT NULL,
    full_name text NOT NULL,
    department_id uuid NOT NULL,
    position_id uuid NOT NULL,
    manager_id uuid,
    user_id uuid UNIQUE,
    status employee_status NOT NULL,
    hired_on date NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT employees_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT employees_tenant_number_key UNIQUE (tenant_id, employee_number),
    FOREIGN KEY (tenant_id, department_id) REFERENCES departments (tenant_id, id),
    FOREIGN KEY (tenant_id, position_id) REFERENCES positions (tenant_id, id),
    FOREIGN KEY (tenant_id, manager_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id)
);
CREATE UNIQUE INDEX employees_tenant_work_email_key ON employees (tenant_id, lower(work_email));

CREATE TABLE employment_histories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    department_id uuid NOT NULL,
    position_id uuid NOT NULL,
    manager_id uuid,
    status employee_status NOT NULL,
    effective_from date NOT NULL,
    effective_to date,
    CONSTRAINT employment_histories_employee_effective_key UNIQUE (employee_id, effective_from),
    CONSTRAINT employment_histories_effective_dates_check CHECK (effective_to IS NULL OR effective_to >= effective_from),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, department_id) REFERENCES departments (tenant_id, id),
    FOREIGN KEY (tenant_id, position_id) REFERENCES positions (tenant_id, id),
    FOREIGN KEY (tenant_id, manager_id) REFERENCES employees (tenant_id, id)
);

CREATE TABLE employee_changes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    instance_id uuid,
    field text NOT NULL,
    old_value jsonb,
    new_value jsonb,
    applied_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id)
);

-- +goose Down
DROP TABLE employee_changes;
DROP TABLE employment_histories;
DROP TABLE employees;
DROP TABLE positions;
DROP TABLE departments;
DROP TYPE employee_status;
