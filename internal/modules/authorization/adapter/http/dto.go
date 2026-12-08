package httpadapter

import "github.com/google/uuid"

type RoleDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Scope    string    `json:"scope"`
	IsActive bool      `json:"is_active"`
}

type CreateRoleRequest struct {
	Name  string `json:"name" binding:"required"`
	Scope string `json:"scope" binding:"required"`
}

type UpdateRoleRequest struct {
	Name     *string `json:"name"`
	IsActive *bool   `json:"is_active"`
}

func roleDTO(id uuid.UUID, name, scope string, isActive bool) RoleDTO {
	return RoleDTO{ID: id, Name: name, Scope: scope, IsActive: isActive}
}
