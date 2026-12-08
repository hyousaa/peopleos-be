package domain

import (
	"net"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	TenantID    uuid.UUID
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    *uuid.UUID
	Before      any
	After       any
	RequestID   string
	IP          net.IP
	OccurredAt  time.Time
}
