-- +goose Up
CREATE TYPE request_type AS ENUM ('onboarding', 'employee_change', 'leave');
CREATE TYPE request_status AS ENUM ('draft', 'submitted', 'in_review', 'approved', 'rejected', 'cancelled');
CREATE TYPE task_status AS ENUM ('pending', 'approved', 'rejected', 'cancelled');

CREATE TABLE workflow_definitions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_definitions_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT workflow_definitions_tenant_name_key UNIQUE (tenant_id, name)
);

CREATE TABLE workflow_versions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    definition_id uuid NOT NULL,
    version_number integer NOT NULL,
    is_active boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_versions_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT workflow_versions_definition_number_key UNIQUE (definition_id, version_number),
    FOREIGN KEY (tenant_id, definition_id) REFERENCES workflow_definitions (tenant_id, id)
);
CREATE UNIQUE INDEX workflow_versions_one_active ON workflow_versions (definition_id) WHERE is_active;

CREATE TABLE workflow_steps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    version_id uuid NOT NULL,
    step_order integer NOT NULL CHECK (step_order > 0),
    approver_rule text NOT NULL,
    CONSTRAINT workflow_steps_version_order_key UNIQUE (version_id, step_order),
    FOREIGN KEY (tenant_id, version_id) REFERENCES workflow_versions (tenant_id, id)
);

CREATE TABLE workflow_instances (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    workflow_definition_id uuid NOT NULL,
    workflow_version_id uuid NOT NULL,
    request_type request_type NOT NULL,
    requester_employee_id uuid NOT NULL,
    subject_employee_id uuid,
    status request_status NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workflow_instances_tenant_id_id_key UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, workflow_definition_id) REFERENCES workflow_definitions (tenant_id, id),
    FOREIGN KEY (tenant_id, workflow_version_id) REFERENCES workflow_versions (tenant_id, id),
    FOREIGN KEY (tenant_id, requester_employee_id) REFERENCES employees (tenant_id, id),
    FOREIGN KEY (tenant_id, subject_employee_id) REFERENCES employees (tenant_id, id)
);

CREATE TABLE approval_tasks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    step_order integer NOT NULL,
    approver_employee_id uuid NOT NULL,
    status task_status NOT NULL,
    decided_at timestamptz,
    version integer NOT NULL DEFAULT 0,
    CONSTRAINT approval_tasks_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT approval_tasks_instance_step_key UNIQUE (instance_id, step_order),
    FOREIGN KEY (tenant_id, instance_id) REFERENCES workflow_instances (tenant_id, id),
    FOREIGN KEY (tenant_id, approver_employee_id) REFERENCES employees (tenant_id, id)
);

CREATE TABLE approval_histories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    task_id uuid NOT NULL,
    actor_employee_id uuid NOT NULL,
    decision task_status NOT NULL,
    comment text,
    decided_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, task_id) REFERENCES approval_tasks (tenant_id, id),
    FOREIGN KEY (tenant_id, actor_employee_id) REFERENCES employees (tenant_id, id)
);

ALTER TABLE employee_changes
    ADD CONSTRAINT employee_changes_instance_fk
    FOREIGN KEY (tenant_id, instance_id) REFERENCES workflow_instances (tenant_id, id);

-- +goose Down
ALTER TABLE employee_changes DROP CONSTRAINT employee_changes_instance_fk;
DROP TABLE approval_histories;
DROP TABLE approval_tasks;
DROP TABLE workflow_instances;
DROP TABLE workflow_steps;
DROP TABLE workflow_versions;
DROP TABLE workflow_definitions;
DROP TYPE task_status;
DROP TYPE request_status;
DROP TYPE request_type;
