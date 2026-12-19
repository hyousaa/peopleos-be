package usecase

import (
	"context"
	"net"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/authorization/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type RoleService struct {
	repo    port.RoleRepository
	auditor auditport.Writer
	tx      database.Transactor
}

func NewRoleService(repo port.RoleRepository, auditor auditport.Writer, tx database.Transactor) *RoleService {
	return &RoleService{repo: repo, auditor: auditor, tx: tx}
}

func (s *RoleService) List(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.RoleAccess, error) {
	roles, err := s.repo.List(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.RoleAccess, 0, len(roles))
	for _, role := range roles {
		permissions, err := s.repo.PermissionsForRole(ctx, q, tenantID, role.ID)
		if err != nil {
			return nil, err
		}
		if permissions == nil {
			permissions = []string{}
		}
		count, err := s.repo.CountUserAssignments(ctx, q, tenantID, role.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, domain.RoleAccess{Role: role, Permissions: permissions, UserCount: count})
	}
	return result, nil
}

func (s *RoleService) Create(ctx context.Context, tenantID uuid.UUID, name, scope string, actorID uuid.UUID, requestID string, ip net.IP) (domain.Role, error) {
	var role domain.Role
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		role = domain.Role{ID: ids.New(), TenantID: tenantID, Name: name, Scope: scope, IsActive: true}
		if err := s.repo.Create(ctx, q, role); err != nil {
			return translate(err)
		}
		return s.audit(ctx, q, tenantID, actorID, "role.created", role.ID, requestID, ip)
	})
	return role, err
}

func (s *RoleService) Update(ctx context.Context, tenantID, id uuid.UUID, name *string, isActive *bool, actorID uuid.UUID, requestID string, ip net.IP) (domain.Role, error) {
	var role domain.Role
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		var err error
		role, err = s.repo.Get(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if role.IsSystem {
			return domain.ErrRoleSystem
		}
		if name != nil {
			if err := s.repo.Rename(ctx, q, tenantID, id, *name); err != nil {
				return translate(err)
			}
		}
		if isActive != nil {
			if err := s.repo.Update(ctx, q, tenantID, id, *isActive); err != nil {
				return err
			}
		}
		role, err = s.repo.Get(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "role.updated", id, requestID, ip)
	})
	return role, err
}

func (s *RoleService) Delete(ctx context.Context, tenantID, id uuid.UUID, actorID uuid.UUID, requestID string, ip net.IP) error {
	return s.tx.WithinTx(ctx, func(q database.Querier) error {
		role, err := s.repo.Get(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		count, err := s.repo.CountUserAssignments(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return domain.ErrRoleInUse
		}
		if role.IsSystem {
			return domain.ErrRoleSystem
		}
		if err := s.repo.Delete(ctx, q, tenantID, id); err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "role.deleted", id, requestID, ip)
	})
}

func (s *RoleService) ReplacePermissions(ctx context.Context, tenantID, id uuid.UUID, keys []string, actorID uuid.UUID, requestID string, ip net.IP) (domain.Role, []string, error) {
	var role domain.Role
	var granted []string
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		var err error
		role, err = s.repo.Get(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if role.IsSystem {
			return domain.ErrRoleSystem
		}
		byKey, err := permissionIDs(ctx, q)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(keys))
		for _, key := range keys {
			permissionID, ok := byKey[key]
			if !ok {
				return domain.ErrInvalidPermission
			}
			ids = append(ids, permissionID)
		}
		if err := s.repo.ReplacePermissions(ctx, q, tenantID, id, ids); err != nil {
			return err
		}
		granted, err = s.repo.PermissionsForRole(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "role.permissions_replaced", id, requestID, ip)
	})
	return role, granted, err
}

func permissionIDs(ctx context.Context, q database.Querier) (map[string]uuid.UUID, error) {
	rows, err := q.Query(ctx, `SELECT id, resource || ':' || action FROM permissions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		result[key] = id
	}
	return result, rows.Err()
}

func (s *RoleService) audit(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, action string, entityID uuid.UUID, requestID string, ip net.IP) error {
	actor, entity := actorID, entityID
	return s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID:    tenantID,
		ActorUserID: &actor,
		Action:      action,
		EntityType:  "role",
		EntityID:    &entity,
		RequestID:   requestID,
		IP:          ip,
	})
}

func translate(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrRoleExists
	}
	return err
}
