package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) Create(ctx context.Context, q database.Querier, notification domain.Notification) error {
	_, err := q.Exec(ctx, `
		INSERT INTO notifications (id, tenant_id, user_id, kind, payload)
		VALUES ($1, $2, $3, $4, $5)
	`, notification.ID, notification.TenantID, notification.UserID, notification.Kind, notification.Payload)
	return err
}

func (r *Repository) List(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, page, perPage int) ([]domain.Notification, int, error) {
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE tenant_id = $1 AND user_id = $2`, tenantID, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, `
		SELECT id, tenant_id, user_id, kind, payload, read_at, created_at
		FROM notifications
		WHERE tenant_id = $1 AND user_id = $2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, tenantID, userID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var notifications []domain.Notification
	for rows.Next() {
		var notification domain.Notification
		if err := rows.Scan(&notification.ID, &notification.TenantID, &notification.UserID, &notification.Kind,
			&notification.Payload, &notification.ReadAt, &notification.CreatedAt); err != nil {
			return nil, 0, err
		}
		notifications = append(notifications, notification)
	}
	return notifications, total, rows.Err()
}

func (r *Repository) MarkRead(ctx context.Context, q database.Querier, tenantID, userID, id uuid.UUID) (int64, error) {
	tag, err := q.Exec(ctx, `UPDATE notifications SET read_at = COALESCE(read_at, now())
		WHERE tenant_id = $1 AND id = $2 AND user_id = $3`, tenantID, id, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) Owner(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (uuid.UUID, error) {
	var owner uuid.UUID
	err := q.QueryRow(ctx, `SELECT user_id FROM notifications WHERE tenant_id = $1 AND id = $2`, tenantID, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrNotFound
	}
	return owner, err
}

func (r *Repository) Subscribers(ctx context.Context, q database.Querier, tenantID uuid.UUID, permission string) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT u.id
		FROM users u
		JOIN user_roles ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id
		JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
		JOIN role_permissions rp ON rp.tenant_id = r.tenant_id AND rp.role_id = r.id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE u.tenant_id = $1 AND u.state = 'active' AND r.is_active AND r.scope = 'tenant'
		  AND p.resource || ':' || p.action = $2
	`, tenantID, permission)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		users = append(users, id)
	}
	return users, rows.Err()
}
