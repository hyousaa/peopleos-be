package usecase

import (
	"context"
	"net"
	"strings"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/organization/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

const maxDepartmentDepth = 1000

type DepartmentUpdate struct {
	Name              *string
	ParentID          *uuid.UUID
	ClearParent       bool
	ManagerEmployeeID *uuid.UUID
	ClearManager      bool
}

type Service struct {
	repo    port.Repository
	auditor auditport.Writer
	tx      database.Transactor
}

func NewService(repo port.Repository, auditor auditport.Writer, tx database.Transactor) *Service {
	return &Service{repo: repo, auditor: auditor, tx: tx}
}

func (s *Service) ListDepartments(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Department, error) {
	return s.repo.ListDepartments(ctx, q, tenantID)
}

func (s *Service) ListPositions(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Position, error) {
	return s.repo.ListPositions(ctx, q, tenantID)
}

func (s *Service) Tree(ctx context.Context, q database.Querier, tenantID uuid.UUID) (domain.Tree, error) {
	departments, err := s.repo.ListDepartments(ctx, q, tenantID)
	if err != nil {
		return domain.Tree{}, err
	}
	positions, err := s.repo.ListPositions(ctx, q, tenantID)
	if err != nil {
		return domain.Tree{}, err
	}
	return domain.Tree{Departments: departments, Positions: positions}, nil
}

func (s *Service) CreateDepartment(ctx context.Context, tenantID uuid.UUID, name string, parentID *uuid.UUID, actorID uuid.UUID, requestID string, ip net.IP) (domain.Department, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Department{}, domain.ErrInvalidName
	}
	var department domain.Department
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		if parentID != nil {
			if _, err := s.repo.GetDepartment(ctx, q, tenantID, *parentID); err != nil {
				return err
			}
		}
		department = domain.Department{ID: ids.New(), TenantID: tenantID, Name: name, ParentID: parentID}
		if err := s.repo.CreateDepartment(ctx, q, department); err != nil {
			return translateDepartment(err)
		}
		return s.audit(ctx, q, tenantID, actorID, "department.created", "department", department.ID, nil, map[string]any{"name": name, "parent_id": parentID}, requestID, ip)
	})
	return department, err
}

func (s *Service) UpdateDepartment(ctx context.Context, tenantID, id uuid.UUID, update DepartmentUpdate, actorID uuid.UUID, requestID string, ip net.IP) (domain.Department, error) {
	var department domain.Department
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		current, err := s.repo.GetDepartment(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		department = current

		if update.Name != nil {
			name := strings.TrimSpace(*update.Name)
			if name == "" {
				return domain.ErrInvalidName
			}
			if name != current.Name {
				if err := s.repo.RenameDepartment(ctx, q, tenantID, id, name); err != nil {
					return translateDepartment(err)
				}
				department.Name = name
				if err := s.audit(ctx, q, tenantID, actorID, "department.updated", "department", id,
					map[string]any{"name": current.Name}, map[string]any{"name": name}, requestID, ip); err != nil {
					return err
				}
			}
		}

		if update.ClearParent || update.ParentID != nil {
			var parentID *uuid.UUID
			if !update.ClearParent {
				parentID = update.ParentID
				if err := s.checkParent(ctx, q, tenantID, id, *parentID); err != nil {
					return err
				}
			}
			if !sameUUID(current.ParentID, parentID) {
				if err := s.repo.SetDepartmentParent(ctx, q, tenantID, id, parentID); err != nil {
					return translateDepartment(err)
				}
				department.ParentID = parentID
				if err := s.audit(ctx, q, tenantID, actorID, "department.updated", "department", id,
					map[string]any{"parent_id": current.ParentID}, map[string]any{"parent_id": parentID}, requestID, ip); err != nil {
					return err
				}
			}
		}

		if update.ClearManager || update.ManagerEmployeeID != nil {
			var managerID *uuid.UUID
			if !update.ClearManager {
				managerID = update.ManagerEmployeeID
				exists, err := s.repo.EmployeeExists(ctx, q, tenantID, *managerID)
				if err != nil {
					return err
				}
				if !exists {
					return domain.ErrEmployeeNotFound
				}
			}
			if !sameUUID(current.ManagerEmployeeID, managerID) {
				if err := s.repo.SetDepartmentManager(ctx, q, tenantID, id, managerID); err != nil {
					return translateDepartment(err)
				}
				department.ManagerEmployeeID = managerID
				if err := s.audit(ctx, q, tenantID, actorID, "department.manager_assigned", "department", id,
					map[string]any{"manager_employee_id": current.ManagerEmployeeID},
					map[string]any{"manager_employee_id": managerID}, requestID, ip); err != nil {
					return err
				}
			}
		}

		return nil
	})
	return department, err
}

func (s *Service) DeleteDepartment(ctx context.Context, tenantID, id uuid.UUID, actorID uuid.UUID, requestID string, ip net.IP) error {
	return s.tx.WithinTx(ctx, func(q database.Querier) error {
		if _, err := s.repo.GetDepartment(ctx, q, tenantID, id); err != nil {
			return err
		}
		employees, err := s.repo.CountActiveEmployeesInDepartment(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		children, err := s.repo.CountChildDepartments(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if employees > 0 || children > 0 {
			return domain.ErrDepartmentInUse
		}
		if err := s.repo.SoftDeleteDepartment(ctx, q, tenantID, id); err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "department.deleted", "department", id, nil, nil, requestID, ip)
	})
}

func (s *Service) CreatePosition(ctx context.Context, tenantID uuid.UUID, title string, actorID uuid.UUID, requestID string, ip net.IP) (domain.Position, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return domain.Position{}, domain.ErrInvalidName
	}
	var position domain.Position
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		position = domain.Position{ID: ids.New(), TenantID: tenantID, Title: title}
		if err := s.repo.CreatePosition(ctx, q, position); err != nil {
			return translatePosition(err)
		}
		return s.audit(ctx, q, tenantID, actorID, "position.created", "position", position.ID, nil, map[string]any{"title": title}, requestID, ip)
	})
	return position, err
}

func (s *Service) UpdatePosition(ctx context.Context, tenantID, id uuid.UUID, title *string, actorID uuid.UUID, requestID string, ip net.IP) (domain.Position, error) {
	var position domain.Position
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		current, err := s.repo.GetPosition(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		position = current
		if title != nil {
			trimmed := strings.TrimSpace(*title)
			if trimmed == "" {
				return domain.ErrInvalidName
			}
			if trimmed != current.Title {
				if err := s.repo.RenamePosition(ctx, q, tenantID, id, trimmed); err != nil {
					return translatePosition(err)
				}
				position.Title = trimmed
				if err := s.audit(ctx, q, tenantID, actorID, "position.updated", "position", id,
					map[string]any{"title": current.Title}, map[string]any{"title": trimmed}, requestID, ip); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return position, err
}

func (s *Service) DeletePosition(ctx context.Context, tenantID, id uuid.UUID, actorID uuid.UUID, requestID string, ip net.IP) error {
	return s.tx.WithinTx(ctx, func(q database.Querier) error {
		if _, err := s.repo.GetPosition(ctx, q, tenantID, id); err != nil {
			return err
		}
		employees, err := s.repo.CountEmployeesInPosition(ctx, q, tenantID, id)
		if err != nil {
			return err
		}
		if employees > 0 {
			return domain.ErrPositionInUse
		}
		if err := s.repo.SoftDeletePosition(ctx, q, tenantID, id); err != nil {
			return err
		}
		return s.audit(ctx, q, tenantID, actorID, "position.deleted", "position", id, nil, nil, requestID, ip)
	})
}

func (s *Service) checkParent(ctx context.Context, q database.Querier, tenantID, id, parentID uuid.UUID) error {
	if id == parentID {
		return domain.ErrDepartmentCycle
	}
	ancestor := parentID
	for i := 0; i < maxDepartmentDepth; i++ {
		if ancestor == id {
			return domain.ErrDepartmentCycle
		}
		department, err := s.repo.GetDepartment(ctx, q, tenantID, ancestor)
		if err != nil {
			return err
		}
		if department.ParentID == nil {
			return nil
		}
		ancestor = *department.ParentID
	}
	return domain.ErrDepartmentCycle
}

func (s *Service) audit(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, action, entityType string, entityID uuid.UUID, before, after any, requestID string, ip net.IP) error {
	actor, entity := actorID, entityID
	return s.auditor.Write(ctx, q, auditdomain.Event{
		TenantID:    tenantID,
		ActorUserID: &actor,
		Action:      action,
		EntityType:  entityType,
		EntityID:    &entity,
		Before:      before,
		After:       after,
		RequestID:   requestID,
		IP:          ip,
	})
}

func translateDepartment(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrDepartmentExists
	}
	return err
}

func translatePosition(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrPositionExists
	}
	return err
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
