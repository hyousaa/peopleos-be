-- +goose Up
CREATE TYPE permission_scope AS ENUM ('tenant', 'department', 'own');

CREATE TABLE roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    name text NOT NULL,
    scope permission_scope NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT roles_tenant_name_key UNIQUE (tenant_id, name)
);

CREATE TABLE permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    resource text NOT NULL,
    action text NOT NULL,
    CONSTRAINT permissions_resource_action_key UNIQUE (resource, action)
);

CREATE TABLE role_permissions (
    tenant_id uuid NOT NULL,
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL REFERENCES permissions(id),
    PRIMARY KEY (role_id, permission_id),
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE user_roles (
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role_id uuid NOT NULL,
    PRIMARY KEY (user_id, role_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id) ON DELETE CASCADE
);

INSERT INTO permissions (resource, action) VALUES
    ('user', 'read'), ('user', 'create'), ('user', 'update'), ('user', 'deactivate'),
    ('role', 'read'), ('role', 'create'), ('role', 'update'), ('role', 'deactivate'),
    ('department', 'read'), ('department', 'create'), ('department', 'update'), ('department', 'deactivate'),
    ('position', 'read'), ('position', 'create'), ('position', 'update'), ('position', 'deactivate'),
    ('employee', 'read'), ('employee', 'create'), ('employee', 'update'), ('employee', 'change-request'), ('employee', 'change-status'),
    ('request', 'read'), ('request', 'create'), ('request', 'cancel'),
    ('approval', 'read'), ('approval', 'decide'),
    ('leave', 'read'), ('leave', 'request'),
    ('leave-policy', 'read'), ('leave-policy', 'manage'),
    ('workflow', 'read'), ('workflow', 'configure'),
    ('audit', 'read'),
    ('dashboard', 'read');

-- +goose Down
DROP TABLE user_roles;
DROP TABLE role_permissions;
DROP TABLE permissions;
DROP TABLE roles;
DROP TYPE permission_scope;
