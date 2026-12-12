package usecase

import (
	"context"
	"net"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type UserView struct {
	ID         uuid.UUID
	Email      string
	State      string
	EmployeeID *uuid.UUID
	Roles      []domain.RoleSummary
}

type UserService struct {
	users     port.UserRepository
	roles     port.RoleValidator
	employees port.EmployeeRepository
	hasher    port.Hasher
	sessions  *SessionService
	auditor   auditport.Writer
	tx        database.Transactor
}

func NewUserService(users port.UserRepository, roles port.RoleValidator, employees port.EmployeeRepository, hasher port.Hasher, sessions *SessionService, auditor auditport.Writer, tx database.Transactor) *UserService {
	return &UserService{users: users, roles: roles, employees: employees, hasher: hasher, sessions: sessions, auditor: auditor, tx: tx}
}

func (s *UserService) Create(ctx context.Context, tenantID uuid.UUID, employeeID uuid.UUID, email, password string, roleIDs []uuid.UUID, actorID uuid.UUID, requestID string, ip net.IP) (domain.User, error) {
	var user domain.User
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		belongs, err := s.employees.BelongsToTenant(ctx, q, tenantID, employeeID)
		if err != nil {
			return err
		}
		if !belongs {
			return domain.ErrEmployeeNotFound
		}
		linked, err := s.employees.HasActiveUser(ctx, q, tenantID, employeeID)
		if err != nil {
			return err
		}
		if linked {
			return domain.ErrAccountExists
		}
		if err := domain.ValidatePassword(password); err != nil {
			return err
		}
		roles, err := s.roles.RolesByIDs(ctx, tenantID, roleIDs)
		if err != nil {
			return err
		}
		if len(roles) != len(roleIDs) {
			return domain.ErrRoleNotFound
		}
		for _, role := range roles {
			if !role.IsActive {
				return domain.ErrRoleInactive
			}
		}
		hash, err := s.hasher.Hash(password)
		if err != nil {
			return err
		}
		user = domain.User{ID: ids.New(), TenantID: tenantID, Email: email, PasswordHash: hash, State: "active"}
		if err := s.users.Create(ctx, q, user); err != nil {
			return err
		}
		if err := s.employees.LinkUser(ctx, q, tenantID, employeeID, user.ID); err != nil {
			return err
		}
		for _, roleID := range roleIDs {
			if _, err := q.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) VALUES ($1, $2, $3)`, tenantID, user.ID, roleID); err != nil {
				return err
			}
		}
		actor, entity := actorID, user.ID
		return s.auditor.Write(ctx, q, auditdomain.Event{
			TenantID:    tenantID,
			ActorUserID: &actor,
			Action:      "user.created",
			EntityType:  "user",
			EntityID:    &entity,
			RequestID:   requestID,
			IP:          ip,
		})
	})
	return user, err
}

func (s *UserService) List(ctx context.Context, q database.Querier, tenantID uuid.UUID, page, perPage int) ([]UserView, int, error) {
	limit, offset := perPage, (page-1)*perPage
	users, total, err := s.users.List(ctx, q, tenantID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}
	rolesByUser, err := s.roles.RolesForUsers(ctx, tenantID, ids)
	if err != nil {
		return nil, 0, err
	}
	views := make([]UserView, 0, len(users))
	for _, user := range users {
		views = append(views, UserView{ID: user.ID, Email: user.Email, State: user.State, EmployeeID: user.EmployeeID, Roles: rolesByUser[user.ID]})
	}
	return views, total, nil
}

func (s *UserService) Update(ctx context.Context, tenantID, targetID, actorID uuid.UUID, state *string, roleIDs *[]uuid.UUID, requestID string, ip net.IP) (UserView, error) {
	var view UserView
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		if _, err := s.users.Get(ctx, q, tenantID, targetID); err != nil {
			return err
		}
		if roleIDs != nil && targetID == actorID {
			return domain.ErrSelfRoleChange
		}
		if roleIDs != nil {
			roles, err := s.roles.RolesByIDs(ctx, tenantID, *roleIDs)
			if err != nil {
				return err
			}
			if len(roles) != len(*roleIDs) {
				return domain.ErrRoleNotFound
			}
			for _, role := range roles {
				if !role.IsActive {
					return domain.ErrRoleInactive
				}
			}
			if err := s.users.ReplaceRoles(ctx, q, tenantID, targetID, *roleIDs); err != nil {
				return err
			}
		}
		action := "user.updated"
		if state != nil {
			if *state != "active" && *state != "inactive" && *state != "suspended" {
				return domain.ErrInvalidState
			}
			if err := s.users.SetState(ctx, q, tenantID, targetID, *state); err != nil {
				return err
			}
			if *state != "active" {
				if err := s.sessions.RevokeAllForUser(ctx, q, tenantID, targetID); err != nil {
					return err
				}
				action = "user.deactivated"
			}
		}
		updated, err := s.users.Get(ctx, q, tenantID, targetID)
		if err != nil {
			return err
		}
		view = UserView{ID: updated.ID, Email: updated.Email, State: updated.State, EmployeeID: updated.EmployeeID, Roles: []domain.RoleSummary{}}
		actor, entity := actorID, targetID
		return s.auditor.Write(ctx, q, auditdomain.Event{
			TenantID:    tenantID,
			ActorUserID: &actor,
			Action:      action,
			EntityType:  "user",
			EntityID:    &entity,
			RequestID:   requestID,
			IP:          ip,
		})
	})
	return view, err
}
