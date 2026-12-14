package domain

import (
	"time"

	"github.com/google/uuid"
)

type Notification struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Kind      string
	Payload   []byte
	ReadAt    *time.Time
	CreatedAt time.Time
}
