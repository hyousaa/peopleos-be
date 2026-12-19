package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
)

type RoleDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Scope    string    `json:"scope"`
	IsActive bool      `json:"is_active"`
	IsSystem bool      `json:"is_system"`
}

type CreateRoleRequest struct {
	Name  string `json:"name" binding:"required"`
	Scope string `json:"scope" binding:"required"`
}

type UpdateRoleRequest struct {
	Name     *string `json:"name"`
	IsActive *bool   `json:"is_active"`
}

type ReplacePermissionsRequest struct {
	Permissions []string `json:"permissions" binding:"required"`
}

type RolePermissionsResponse struct {
	Role        RoleDTO  `json:"role"`
	Permissions []string `json:"permissions"`
}

type PermissionListResponse struct {
	Permissions []domain.Permission `json:"permissions"`
}

type RoleAccessDTO struct {
	RoleDTO
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"user_count"`
}

type RoleListResponse struct {
	Data []RoleAccessDTO `json:"data"`
}

func roleDTO(id uuid.UUID, name, scope string, isActive, isSystem bool) RoleDTO {
	return RoleDTO{ID: id, Name: name, Scope: scope, IsActive: isActive, IsSystem: isSystem}
}
