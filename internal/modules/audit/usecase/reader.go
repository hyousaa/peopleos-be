package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
)

const auditPermission = "audit:read"

type Reader struct {
	repo   port.Reader
	scopes authport.ScopeReader
}

func NewReader(repo port.Reader, scopes authport.ScopeReader) *Reader {
	return &Reader{repo: repo, scopes: scopes}
}

func (r *Reader) Verify(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, from, to *string) (int, int, *uuid.UUID, error) {
	if err := r.requireTenantScope(ctx, tenantID, actorID); err != nil {
		return 0, 0, nil, err
	}
	return r.repo.Verify(ctx, q, tenantID, from, to)
}

func (r *Reader) Export(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, filter port.Filter) ([]byte, error) {
	if err := r.requireTenantScope(ctx, tenantID, actorID); err != nil {
		return nil, err
	}
	return r.repo.Export(ctx, q, tenantID, filter)
}

func (r *Reader) requireTenantScope(ctx context.Context, tenantID, actorID uuid.UUID) error {
	scopes, err := r.scopes.ScopesFor(ctx, tenantID, actorID, auditPermission)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if scope == "tenant" {
			return nil
		}
	}
	return port.ErrForbidden
}

func (r *Reader) List(ctx context.Context, q database.Querier, tenantID, actorID uuid.UUID, filter port.Filter) ([]domain.EventRow, int, error) {
	scopes, err := r.scopes.ScopesFor(ctx, tenantID, actorID, auditPermission)
	if err != nil {
		return nil, 0, err
	}
	tenantScope := false
	for _, scope := range scopes {
		if scope == "tenant" {
			tenantScope = true
			break
		}
	}
	if !tenantScope {
		return nil, 0, port.ErrForbidden
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PerPage < 1 || filter.PerPage > 100 {
		filter.PerPage = 20
	}
	return r.repo.List(ctx, q, tenantID, filter)
}
