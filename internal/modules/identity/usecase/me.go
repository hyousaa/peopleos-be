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
}

func NewMeService(users port.UserRepository) *MeService {
	return &MeService{users: users}
}

func (s *MeService) Get(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID) (MeView, error) {
	user, err := s.users.Get(ctx, q, tenantID, userID)
	if err != nil {
		return MeView{}, err
	}
	return MeView{
		ID:          user.ID,
		TenantID:    user.TenantID,
		Email:       user.Email,
		State:       user.State,
		Roles:       []domain.RoleSummary{},
		Permissions: []string{},
	}, nil
}
