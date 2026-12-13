-- +goose Up
ALTER TABLE departments ADD COLUMN manager_employee_id uuid;

ALTER TABLE departments
    ADD CONSTRAINT departments_tenant_manager_fk
    FOREIGN KEY (tenant_id, manager_employee_id) REFERENCES employees (tenant_id, id);

INSERT INTO permissions (resource, action) VALUES ('organisation', 'read')
ON CONFLICT (resource, action) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE resource = 'organisation' AND action = 'read');
DELETE FROM permissions WHERE resource = 'organisation' AND action = 'read';
ALTER TABLE departments DROP CONSTRAINT departments_tenant_manager_fk;
ALTER TABLE departments DROP COLUMN manager_employee_id;
