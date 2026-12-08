package port

import (
	"context"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Writer interface {
	Write(ctx context.Context, q database.Querier, event domain.Event) error
}
