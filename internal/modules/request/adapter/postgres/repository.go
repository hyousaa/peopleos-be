package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/request/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) ActiveVersion(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID) (domain.Version, error) {
	var version domain.Version
	err := q.QueryRow(ctx, `SELECT id FROM workflow_versions
		WHERE tenant_id = $1 AND definition_id = $2 AND is_active LIMIT 1`, tenantID, definitionID).Scan(&version.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Version{}, domain.ErrDefinitionUnusable
	}
	if err != nil {
		return domain.Version{}, err
	}
	steps, err := r.VersionSteps(ctx, q, tenantID, version.ID)
	version.Steps = steps
	return version, err
}

func (r *Repository) VersionSteps(ctx context.Context, q database.Querier, tenantID, versionID uuid.UUID) ([]domain.Step, error) {
	rows, err := q.Query(ctx, `SELECT step_order, approver_rule FROM workflow_steps
		WHERE tenant_id = $1 AND version_id = $2 ORDER BY step_order`, tenantID, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var steps []domain.Step
	for rows.Next() {
		var step domain.Step
		if err := rows.Scan(&step.Order, &step.Rule); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

func (r *Repository) EmployeeForUser(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.EmployeeRef, error) {
	return r.employee(ctx, q, `WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL`, tenantID, userID)
}

func (r *Repository) EmployeeByID(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (domain.EmployeeRef, error) {
	return r.employee(ctx, q, `WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, tenantID, employeeID)
}

func (r *Repository) employee(ctx context.Context, q database.Querier, where string, tenantID, id uuid.UUID) (domain.EmployeeRef, error) {
	var ref domain.EmployeeRef
	err := q.QueryRow(ctx, `SELECT id, manager_id, status::text FROM employees `+where, tenantID, id).
		Scan(&ref.ID, &ref.ManagerID, &ref.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.EmployeeRef{}, domain.ErrRequesterMissing
	}
	return ref, err
}

func (r *Repository) EmployeeForRole(ctx context.Context, q database.Querier, tenantID uuid.UUID, roleName string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT e.id FROM employees e
		JOIN users u ON u.tenant_id = e.tenant_id AND u.id = e.user_id
		JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
		JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		WHERE e.tenant_id = $1 AND lower(r.name) = lower($2) AND r.is_active
		  AND e.status = 'active' AND e.deleted_at IS NULL
		ORDER BY e.employee_number LIMIT 1
	`, tenantID, roleName).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrApproverUnresolved
	}
	return id, err
}

func (r *Repository) EmployeeForUserID(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM employees
		WHERE tenant_id = $1 AND user_id = $2 AND status = 'active' AND deleted_at IS NULL`, tenantID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrApproverUnresolved
	}
	return id, err
}

func (r *Repository) EmployeeUser(ctx context.Context, q database.Querier, tenantID, employeeID uuid.UUID) (uuid.UUID, bool, error) {
	var userID *uuid.UUID
	err := q.QueryRow(ctx, `SELECT user_id FROM employees WHERE tenant_id = $1 AND id = $2`, tenantID, employeeID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	if userID == nil {
		return uuid.Nil, false, nil
	}
	return *userID, true, nil
}

func (r *Repository) RequesterInManagedDepartment(ctx context.Context, q database.Querier, tenantID, requesterID, managerID uuid.UUID) (bool, error) {
	var managed bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM employees e
			JOIN departments d ON d.tenant_id = e.tenant_id AND d.id = e.department_id
			WHERE e.tenant_id = $1 AND e.id = $2 AND d.manager_employee_id = $3
		)
	`, tenantID, requesterID, managerID).Scan(&managed)
	return managed, err
}

const instanceColumns = `wi.id, wi.tenant_id, wi.workflow_definition_id, wi.workflow_version_id, wi.request_type::text,
	wi.requester_employee_id, wi.subject_employee_id, wi.status::text, wi.payload, wi.created_at, wi.updated_at`

func scanInstance(row pgx.Row) (domain.Instance, error) {
	var instance domain.Instance
	err := row.Scan(&instance.ID, &instance.TenantID, &instance.DefinitionID, &instance.VersionID, &instance.RequestType,
		&instance.RequesterEmployeeID, &instance.SubjectEmployeeID, &instance.Status, &instance.Payload,
		&instance.CreatedAt, &instance.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Instance{}, domain.ErrInstanceNotFound
	}
	return instance, err
}

func (r *Repository) CreateInstance(ctx context.Context, q database.Querier, instance domain.Instance) error {
	_, err := q.Exec(ctx, `
		INSERT INTO workflow_instances (id, tenant_id, workflow_definition_id, workflow_version_id, request_type,
			requester_employee_id, subject_employee_id, status, payload)
		VALUES ($1, $2, $3, $4, $5::request_type, $6, $7, $8::request_status, $9)
	`, instance.ID, instance.TenantID, instance.DefinitionID, instance.VersionID, instance.RequestType,
		instance.RequesterEmployeeID, instance.SubjectEmployeeID, instance.Status, instance.Payload)
	return err
}

func (r *Repository) GetInstance(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Instance, error) {
	return scanInstance(q.QueryRow(ctx, `SELECT `+instanceColumns+` FROM workflow_instances wi WHERE wi.tenant_id = $1 AND wi.id = $2`, tenantID, id))
}

func (r *Repository) UpdateInstanceStatus(ctx context.Context, q database.Querier, tenantID, id uuid.UUID, status string) error {
	_, err := q.Exec(ctx, `UPDATE workflow_instances SET status = $1::request_status, updated_at = now()
		WHERE tenant_id = $2 AND id = $3`, status, tenantID, id)
	return err
}

func (r *Repository) ListInstances(ctx context.Context, q database.Querier, tenantID uuid.UUID, scope domain.Scope, filter domain.Filter) ([]domain.Instance, int, error) {
	status := filter.Status
	requestType := filter.RequestType
	const where = `WHERE wi.tenant_id = $4
		AND ($1::bool OR wi.requester_employee_id = $2
			OR ($3::uuid IS NOT NULL AND e.department_id IN (
				SELECT d.id FROM departments d WHERE d.tenant_id = $4 AND d.manager_employee_id = $3)))
		AND ($5 = '' OR wi.status::text = $5)
		AND ($6 = '' OR wi.request_type::text = $6)`
	from := `FROM workflow_instances wi
		LEFT JOIN employees e ON e.tenant_id = wi.tenant_id AND e.id = wi.requester_employee_id `

	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) `+from+where, scope.All, scope.OwnEmployeeID, scope.ManagedBy, tenantID, status, requestType).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `SELECT `+instanceColumns+` `+from+where+` ORDER BY wi.created_at DESC LIMIT $7 OFFSET $8`,
		scope.All, scope.OwnEmployeeID, scope.ManagedBy, tenantID, status, requestType, filter.PerPage, (filter.Page-1)*filter.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var instances []domain.Instance
	for rows.Next() {
		instance, err := scanInstance(rows)
		if err != nil {
			return nil, 0, err
		}
		instances = append(instances, instance)
	}
	return instances, total, rows.Err()
}

func (r *Repository) CreateTask(ctx context.Context, q database.Querier, task domain.Task) error {
	_, err := q.Exec(ctx, `INSERT INTO approval_tasks (id, tenant_id, instance_id, step_order, approver_employee_id, status)
		VALUES ($1, $2, $3, $4, $5, $6::task_status)`,
		task.ID, task.TenantID, task.InstanceID, task.StepOrder, task.ApproverEmployeeID, task.Status)
	return err
}

func (r *Repository) GetTask(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Task, error) {
	var task domain.Task
	err := q.QueryRow(ctx, `SELECT id, tenant_id, instance_id, step_order, approver_employee_id, status::text, version, decided_at
		FROM approval_tasks WHERE tenant_id = $1 AND id = $2`, tenantID, id).
		Scan(&task.ID, &task.TenantID, &task.InstanceID, &task.StepOrder, &task.ApproverEmployeeID, &task.Status, &task.Version, &task.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Task{}, domain.ErrTaskNotFound
	}
	return task, err
}

func (r *Repository) PendingTasks(ctx context.Context, q database.Querier, tenantID, approverID uuid.UUID) ([]domain.PendingTask, error) {
	rows, err := q.Query(ctx, `
		SELECT t.id, t.tenant_id, t.instance_id, t.step_order, t.approver_employee_id, t.status::text, t.version, t.decided_at,
			wi.request_type::text, wi.requester_employee_id, e.full_name, wi.subject_employee_id, wi.created_at
		FROM approval_tasks t
		JOIN workflow_instances wi ON wi.tenant_id = t.tenant_id AND wi.id = t.instance_id
		JOIN employees e ON e.tenant_id = wi.tenant_id AND e.id = wi.requester_employee_id
		WHERE t.tenant_id = $1 AND t.approver_employee_id = $2 AND t.status = 'pending' AND wi.status = 'in_review'
		ORDER BY t.step_order, wi.created_at
	`, tenantID, approverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []domain.PendingTask
	for rows.Next() {
		var task domain.PendingTask
		if err := rows.Scan(&task.ID, &task.TenantID, &task.InstanceID, &task.StepOrder, &task.ApproverEmployeeID,
			&task.Status, &task.Version, &task.DecidedAt, &task.RequestType, &task.Requester, &task.RequesterName, &task.Subject, &task.CreatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (r *Repository) DecideTask(ctx context.Context, q database.Querier, tenantID, taskID uuid.UUID, expectedVersion int, status string) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE approval_tasks
		SET status = $1::task_status, decided_at = now(), version = version + 1
		WHERE tenant_id = $2 AND id = $3 AND status = 'pending' AND version = $4`,
		status, tenantID, taskID, expectedVersion)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) AddDecision(ctx context.Context, q database.Querier, tenantID, taskID, actorID uuid.UUID, decision, comment string) error {
	_, err := q.Exec(ctx, `INSERT INTO approval_histories (tenant_id, task_id, actor_employee_id, decision, comment)
		VALUES ($1, $2, $3, $4::task_status, NULLIF($5, ''))`, tenantID, taskID, actorID, decision, comment)
	return err
}

func (r *Repository) Transitions(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) ([]domain.Transition, error) {
	rows, err := q.Query(ctx, `
		SELECT action, actor_user_id, occurred_at, after_value
		FROM audit_logs
		WHERE tenant_id = $1 AND entity_type = 'workflow_instance' AND entity_id = $2
		ORDER BY occurred_at, id
	`, tenantID, instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []domain.Transition
	for rows.Next() {
		var entry domain.Transition
		if err := rows.Scan(&entry.Action, &entry.ActorUserID, &entry.OccurredAt, &entry.After); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
