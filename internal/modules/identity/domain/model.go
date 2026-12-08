package domain

import (
	"errors"
	"net"
	"time"

	"github.com/google/uuid"
)

var ErrSessionNotFound = errors.New("session not found")

type User struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Email        string
	PasswordHash string
	EmployeeID   *uuid.UUID
	State        string
	FailedLogins int
	LockedUntil  *time.Time
}

type PasswordReset struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	TokenHash []byte
	ExpiresAt time.Time
	UsedAt    *time.Time
}

type RoleSummary struct {
	ID       uuid.UUID
	Name     string
	Scope    string
	IsActive bool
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
