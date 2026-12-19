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

type RoleAccess struct {
	Role        Role
	Permissions []string
	UserCount   int
}

type Permission struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
	Key      string `json:"key"`
}
