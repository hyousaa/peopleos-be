package domain

import (
	"errors"
	"net"
	"time"

	"github.com/google/uuid"
)

var ErrSessionNotFound = errors.New("session not found")

type User struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Email    string
	State    string
}

type Session struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	UserID     uuid.UUID
	TokenHash  []byte
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         net.IP
}
