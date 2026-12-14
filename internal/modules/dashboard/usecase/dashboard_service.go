package usecase

import (
	"context"

	"github.com/google/uuid"

	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/dashboard/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

type Service struct {
	repo    port.Repository
	checker authport.PermissionChecker
	scopes  authport.ScopeReader
}

func NewService(repo port.Repository, checker authport.PermissionChecker, scopes authport.ScopeReader) *Service {
	return &Service{repo: repo, checker: checker, scopes: scopes}
}

func (s *Service) Summary(ctx context.Context, q database.Querier, tenantID, userID uuid.UUID, departmentID *uuid.UUID) (domain.Summary, error) {
	permissions, err := s.checker.PermissionsForUser(ctx, tenantID, userID)
	if err != nil {
		return domain.Summary{}, err
	}
	_, canDashboard := permissions["dashboard:read"]
	_, canApprove := permissions["approval:decide"]
	if !canDashboard && !canApprove {
		return domain.Summary{}, domain.ErrForbidden
	}
	employeeID, hasEmployee, err := s.repo.EmployeeForUser(ctx, q, tenantID, userID)
	if err != nil {
		return domain.Summary{}, err
	}

	var summary domain.Summary
	if canDashboard {
		if scope, ok, err := s.scopeFor(ctx, tenantID, userID, "employee:read", employeeID, hasEmployee); err != nil {
			return domain.Summary{}, err
		} else if ok {
			count, err := s.repo.Headcount(ctx, q, tenantID, scope, departmentID)
			if err != nil {
				return domain.Summary{}, err
			}
			summary.Headcount = &count
			summary.DepartmentID = departmentID
		}
		if scope, ok, err := s.scopeFor(ctx, tenantID, userID, "request:read", employeeID, hasEmployee); err != nil {
			return domain.Summary{}, err
		} else if ok {
			counts, err := s.repo.RequestCounts(ctx, q, tenantID, scope)
			if err != nil {
				return domain.Summary{}, err
			}
			summary.RequestsByStatus = counts
		}
	}
	if canApprove {
		count := 0
		if hasEmployee {
			count, err = s.repo.PendingCount(ctx, q, tenantID, employeeID)
			if err != nil {
				return domain.Summary{}, err
			}
		}
		summary.PendingApprovals = &count
	}
	if summary.Headcount == nil && summary.RequestsByStatus == nil && summary.PendingApprovals == nil {
		return domain.Summary{}, domain.ErrForbidden
	}
	return summary, nil
}

func (s *Service) scopeFor(ctx context.Context, tenantID, userID uuid.UUID, permission string, employeeID uuid.UUID, hasEmployee bool) (domain.Scope, bool, error) {
	scopes, err := s.scopes.ScopesFor(ctx, tenantID, userID, permission)
	if err != nil {
		return domain.Scope{}, false, err
	}
	scope := domain.Scope{Employee: employeeID}
	allowed := false
	for _, value := range scopes {
		switch value {
		case "tenant":
			scope.All, allowed = true, true
		case "own":
			if hasEmployee {
				scope.Own, allowed = true, true
			}
		case "department":
			if hasEmployee {
				id := employeeID
				scope.ManagedBy, allowed = &id, true
			}
		}
	}
	return scope, allowed, nil
}
