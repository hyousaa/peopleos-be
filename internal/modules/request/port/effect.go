package port

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

// ApprovalEffect applies the consequence of a final approval inside the
// approval transaction. Implementations must be idempotent.
type ApprovalEffect interface {
	Apply(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error
}

// Effects runs several approval effects in order. Each effect is expected to
// no-op for request types it does not own.
type Effects []ApprovalEffect

func (e Effects) Apply(ctx context.Context, q database.Querier, tenantID, instanceID uuid.UUID) error {
	for _, effect := range e {
		if err := effect.Apply(ctx, q, tenantID, instanceID); err != nil {
			return err
		}
	}
	return nil
}
