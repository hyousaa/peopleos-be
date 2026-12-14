package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Repository interface {
	Create(ctx context.Context, q database.Querier, notification domain.Notification) error
	List(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, page, perPage int) ([]domain.Notification, int, error)
	MarkRead(ctx context.Context, q database.Querier, tenantID, userID, id uuid.UUID) (int64, error)
	Owner(ctx context.Context, q database.Querier, tenantID, id uuid.UUID) (uuid.UUID, error)
	Subscribers(ctx context.Context, q database.Querier, tenantID uuid.UUID, permission string) ([]uuid.UUID, error)
}

type Notifier interface {
	Notify(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, kind string, payload map[string]any) error
	NotifyPermission(ctx context.Context, q database.Querier, tenantID uuid.UUID, permission, kind string, payload map[string]any, exclude *uuid.UUID) error
}
