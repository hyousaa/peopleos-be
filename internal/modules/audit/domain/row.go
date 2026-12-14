package domain

import (
	"time"

	"github.com/google/uuid"
)

type EventRow struct {
	ID          uuid.UUID
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    *uuid.UUID
	Before      []byte
	After       []byte
	RequestID   *string
	IP          *string
	OccurredAt  time.Time
}
