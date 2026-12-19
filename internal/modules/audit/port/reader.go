package port

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

var ErrForbidden = errors.New("audit read requires tenant scope")

type Filter struct {
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    *uuid.UUID
	From        *time.Time
	To          *time.Time
	Page        int
	PerPage     int
}

type Reader interface {
	List(ctx context.Context, q database.Querier, tenantID uuid.UUID, filter Filter) ([]domain.EventRow, int, error)
	Verify(ctx context.Context, q database.Querier, tenantID uuid.UUID, from, to *string) (int, int, *uuid.UUID, error)
	Export(ctx context.Context, q database.Querier, tenantID uuid.UUID, filter Filter) ([]byte, error)
}
