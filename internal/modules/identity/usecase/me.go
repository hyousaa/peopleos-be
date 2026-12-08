package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type MeView struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Email       string
	State       string
	Roles       []domain.RoleSummary
	Permissions []string
}

type MeService struct {
	users port.UserRepository
	roles port.RoleReader
}

func NewMeService(users port.UserRepository, roles port.RoleReader) *MeService {
	return &MeService{users: users, roles: roles}
}

func (s *MeService) Get(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (MeView, error) {
	user, err := s.users.Get(ctx, q, tenantID, userID)
	if err != nil {
		return MeView{}, err
	}
	roles, err := s.roles.RolesForUser(ctx, tenantID, userID)
	if err != nil {
		return MeView{}, err
	}
	permissions, err := s.roles.PermissionsForUser(ctx, tenantID, userID)
	if err != nil {
		return MeView{}, err
	}
	if roles == nil {
		roles = []domain.RoleSummary{}
	}
	if permissions == nil {
		permissions = []string{}
	}
	return MeView{
		ID:          user.ID,
		TenantID:    user.TenantID,
		Email:       user.Email,
		State:       user.State,
		Roles:       roles,
		Permissions: permissions,
	}, nil
}
