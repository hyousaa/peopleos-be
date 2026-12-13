package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type UserRepository struct{}

func NewUserRepository() *UserRepository {
	return &UserRepository{}
}

const userColumns = `users.id, users.tenant_id, users.email, users.password_hash, users.state::text, users.failed_logins, users.locked_until,
	(SELECT e.id FROM employees e WHERE e.user_id = users.id AND e.tenant_id = users.tenant_id LIMIT 1)`

func scanUser(row pgx.Row) (domain.User, error) {
	var user domain.User
	err := row.Scan(&user.ID, &user.TenantID, &user.Email, &user.PasswordHash, &user.State, &user.FailedLogins, &user.LockedUntil, &user.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	return user, err
}

func (r *UserRepository) Get(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (domain.User, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE tenant_id = $1 AND id = $2`, tenantID, userID))
}

func (r *UserRepository) FindByEmail(ctx context.Context, q database.Querier, email string) ([]domain.User, error) {
	rows, err := q.Query(ctx, `SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []domain.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (r *UserRepository) FindByEmailInTenant(ctx context.Context, q database.Querier, email, tenantSlug string) ([]domain.User, error) {
	rows, err := q.Query(ctx, `SELECT `+userColumns+` FROM users JOIN tenants t ON t.id = users.tenant_id
		WHERE lower(users.email) = lower($1) AND lower(t.slug) = lower($2)`, email, tenantSlug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []domain.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (r *UserRepository) Create(ctx context.Context, q database.Querier, user domain.User) error {
	_, err := q.Exec(ctx, `
		INSERT INTO users (id, tenant_id, email, password_hash, state)
		VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5, ''), 'active')::account_state)
	`, user.ID, user.TenantID, user.Email, user.PasswordHash, user.State)
	return err
}

func (r *UserRepository) UpdatePassword(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, hash string) error {
	_, err := q.Exec(ctx, `UPDATE users SET password_hash = $1, updated_at = now() WHERE tenant_id = $2 AND id = $3`, hash, tenantID, userID)
	return err
}

func (r *UserRepository) SetState(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, state string) error {
	_, err := q.Exec(ctx, `UPDATE users SET state = $1::account_state, updated_at = now() WHERE tenant_id = $2 AND id = $3`, state, tenantID, userID)
	return err
}

func (r *UserRepository) List(ctx context.Context, q database.Querier, tenantID uuid.UUID, limit, offset int) ([]domain.User, int, error) {
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM users WHERE tenant_id = $1`, tenantID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `SELECT `+userColumns+` FROM users WHERE tenant_id = $1 ORDER BY email LIMIT $2 OFFSET $3`, tenantID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var users []domain.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, user)
	}
	return users, total, rows.Err()
}

func (r *UserRepository) CountLinkedEmployees(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (int, error) {
	var count int
	err := q.QueryRow(ctx, `SELECT count(*) FROM employees WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID).Scan(&count)
	return count, err
}

func (r *UserRepository) UpdateLoginState(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, failures int, lockedUntil *time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET failed_logins = $1, locked_until = $2, updated_at = now() WHERE tenant_id = $3 AND id = $4`, failures, lockedUntil, tenantID, userID)
	return err
}

func (r *UserRepository) ReplaceRoles(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if _, err := q.Exec(ctx, `DELETE FROM user_roles WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID); err != nil {
		return err
	}
	for _, roleID := range roleIDs {
		if _, err := q.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenantID, userID, roleID); err != nil {
			return err
		}
	}
	return nil
}
