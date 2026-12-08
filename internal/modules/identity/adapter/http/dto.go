package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
)

type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type UserDTO struct {
	ID          uuid.UUID            `json:"id"`
	Email       string               `json:"email"`
	TenantID    uuid.UUID            `json:"tenant_id"`
	State       string               `json:"state"`
	Roles       []domain.RoleSummary `json:"roles"`
	Permissions []string             `json:"permissions"`
}

type LoginResponse struct {
	User UserDTO `json:"user"`
}

type ResetIssueRequest struct {
	Email string `json:"email" binding:"required"`
}

type ResetIssueResponse struct {
	Status     string `json:"status"`
	ResetToken string `json:"reset_token,omitempty"`
}

type ResetConfirmRequest struct {
	Token       string `json:"token" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

func userDTO(id, tenantID uuid.UUID, email, state string, roles []domain.RoleSummary, permissions []string) UserDTO {
	if roles == nil {
		roles = []domain.RoleSummary{}
	}
	if permissions == nil {
		permissions = []string{}
	}
	return UserDTO{ID: id, TenantID: tenantID, Email: email, State: state, Roles: roles, Permissions: permissions}
}
