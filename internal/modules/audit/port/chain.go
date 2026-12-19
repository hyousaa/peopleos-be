package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type ChainReader interface {
	Verify(ctx context.Context, q database.Querier, tenantID uuid.UUID, from, to *string) (checked int, brokenAt *uuid.UUID, err error)
	Export(ctx context.Context, q database.Querier, tenantID uuid.UUID, filter Filter) ([]byte, error)
}
