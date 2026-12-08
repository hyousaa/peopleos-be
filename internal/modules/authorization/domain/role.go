package domain

import "github.com/google/uuid"

type Role struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Name     string
	Scope    string
	IsActive bool
	IsSystem bool
}

type Permission struct {
	Resource string
	Action   string
	Key      string
}
