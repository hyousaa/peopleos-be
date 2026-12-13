package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
)

type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
	Tenant   string `json:"tenant"`
}

type RoleSummaryDTO struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Scope string    `json:"scope"`
}

type UserDTO struct {
	ID          uuid.UUID        `json:"id"`
	Email       string           `json:"email"`
	TenantID    uuid.UUID        `json:"tenant_id"`
	State       string           `json:"state"`
	Roles       []RoleSummaryDTO `json:"roles"`
	Permissions []string         `json:"permissions"`
}

type LoginResponse struct {
	User UserDTO `json:"user"`
}

type UpdateUserRequest struct {
	State   *string      `json:"state"`
	RoleIDs *[]uuid.UUID `json:"role_ids"`
}

type CreateUserRequest struct {
	EmployeeID string      `json:"employee_id" binding:"required"`
	Email      string      `json:"email" binding:"required"`
	Password   string      `json:"password" binding:"required"`
	RoleIDs    []uuid.UUID `json:"role_ids"`
}

type UserListItem struct {
	ID         uuid.UUID        `json:"id"`
	Email      string           `json:"email"`
	State      string           `json:"state"`
	EmployeeID *uuid.UUID       `json:"employee_id"`
	Roles      []RoleSummaryDTO `json:"roles"`
}

type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

type UserListResponse struct {
	Data []UserListItem `json:"data"`
	Meta Meta           `json:"meta"`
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
	result := RoleSummaries(roles)
	if result == nil {
		result = []RoleSummaryDTO{}
	}
	if permissions == nil {
		permissions = []string{}
	}
	return UserDTO{ID: id, TenantID: tenantID, Email: email, State: state, Roles: result, Permissions: permissions}
}

func RoleSummaries(roles []domain.RoleSummary) []RoleSummaryDTO {
	result := make([]RoleSummaryDTO, 0, len(roles))
	for _, role := range roles {
		result = append(result, RoleSummaryDTO{ID: role.ID, Name: role.Name, Scope: role.Scope})
	}
	return result
}
