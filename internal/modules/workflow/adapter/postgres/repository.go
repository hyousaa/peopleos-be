package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) ListDefinitions(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Definition, error) {
	rows, err := q.Query(ctx, `SELECT id, tenant_id, name FROM workflow_definitions WHERE tenant_id = $1 ORDER BY lower(name)`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var definitions []domain.Definition
	for rows.Next() {
		var definition domain.Definition
		if err := rows.Scan(&definition.ID, &definition.TenantID, &definition.Name); err != nil {
			return nil, err
		}
		definitions = append(definitions, definition)
	}
	return definitions, rows.Err()
}

func (r *Repository) FindDefinitionByName(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (domain.Definition, error) {
	var definition domain.Definition
	err := q.QueryRow(ctx, `SELECT id, tenant_id, name FROM workflow_definitions
		WHERE tenant_id = $1 AND lower(name) = lower($2)`, tenantID, name).
		Scan(&definition.ID, &definition.TenantID, &definition.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Definition{}, domain.ErrDefinitionNotFound
	}
	return definition, err
}

func (r *Repository) GetDefinition(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (domain.Definition, error) {
	var definition domain.Definition
	err := q.QueryRow(ctx, `SELECT id, tenant_id, name FROM workflow_definitions WHERE tenant_id = $1 AND id = $2`, tenantID, id).
		Scan(&definition.ID, &definition.TenantID, &definition.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Definition{}, domain.ErrDefinitionNotFound
	}
	return definition, err
}

func (r *Repository) CreateDefinition(ctx context.Context, q database.Querier, definition domain.Definition) error {
	_, err := q.Exec(ctx, `INSERT INTO workflow_definitions (id, tenant_id, name) VALUES ($1, $2, $3)`,
		definition.ID, definition.TenantID, definition.Name)
	return err
}

func (r *Repository) ListVersions(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID) ([]domain.Version, error) {
	rows, err := q.Query(ctx, `SELECT id, tenant_id, definition_id, version_number, is_active
		FROM workflow_versions WHERE tenant_id = $1 AND definition_id = $2 ORDER BY version_number`, tenantID, definitionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var versions []domain.Version
	for rows.Next() {
		var version domain.Version
		if err := rows.Scan(&version.ID, &version.TenantID, &version.DefinitionID, &version.Number, &version.IsActive); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

func (r *Repository) GetVersionByNumber(ctx context.Context, q database.Querier, tenantID, definitionID uuid.UUID, number int) (domain.Version, error) {
	var version domain.Version
	err := q.QueryRow(ctx, `SELECT id, tenant_id, definition_id, version_number, is_active
		FROM workflow_versions WHERE tenant_id = $1 AND definition_id = $2 AND version_number = $3`, tenantID, definitionID, number).
		Scan(&version.ID, &version.TenantID, &version.DefinitionID, &version.Number, &version.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Version{}, domain.ErrVersionNotFound
	}
	return version, err
}

func (r *Repository) NextVersionNumber(ctx context.Context, q database.Querier, definitionID uuid.UUID) (int, error) {
	var next int
	err := q.QueryRow(ctx, `SELECT COALESCE(max(version_number), 0) + 1 FROM workflow_versions WHERE definition_id = $1`, definitionID).Scan(&next)
	return next, err
}

func (r *Repository) CreateVersion(ctx context.Context, q database.Querier, version domain.Version) error {
	if _, err := q.Exec(ctx, `INSERT INTO workflow_versions (id, tenant_id, definition_id, version_number, is_active)
		VALUES ($1, $2, $3, $4, false)`, version.ID, version.TenantID, version.DefinitionID, version.Number); err != nil {
		return err
	}
	for _, step := range version.Steps {
		if _, err := q.Exec(ctx, `INSERT INTO workflow_steps (id, tenant_id, version_id, step_order, approver_rule)
			VALUES ($1, $2, $3, $4, $5)`, step.ID, version.TenantID, version.ID, step.Order, step.Rule); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ActivateVersion(ctx context.Context, q database.Querier, tenantID, definitionID, versionID uuid.UUID) error {
	if _, err := q.Exec(ctx, `UPDATE workflow_versions SET is_active = false WHERE tenant_id = $1 AND definition_id = $2`, tenantID, definitionID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE workflow_versions SET is_active = true WHERE tenant_id = $1 AND definition_id = $2 AND id = $3`, tenantID, definitionID, versionID)
	return err
}

func (r *Repository) StepsForVersion(ctx context.Context, q database.Querier, tenantID, versionID uuid.UUID) ([]domain.Step, error) {
	rows, err := q.Query(ctx, `SELECT id, step_order, approver_rule FROM workflow_steps
		WHERE tenant_id = $1 AND version_id = $2 ORDER BY step_order`, tenantID, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var steps []domain.Step
	for rows.Next() {
		var step domain.Step
		if err := rows.Scan(&step.ID, &step.Order, &step.Rule); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

func (r *Repository) RoleActive(ctx context.Context, q database.Querier, tenantID uuid.UUID, name string) (bool, error) {
	var active bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM roles
		WHERE tenant_id = $1 AND lower(name) = lower($2) AND is_active)`, tenantID, name).Scan(&active)
	return active, err
}

func (r *Repository) UserExists(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE tenant_id = $1 AND id = $2)`, tenantID, userID).Scan(&exists)
	return exists, err
}
