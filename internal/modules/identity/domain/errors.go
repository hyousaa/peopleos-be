package domain

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrTenantRequired     = errors.New("tenant required")
	ErrInvalidResetToken  = errors.New("invalid reset token")
	ErrAccountExists      = errors.New("account exists")
	ErrRoleNotFound       = errors.New("role not found")
	ErrRoleInactive       = errors.New("role inactive")
	ErrInvalidPagination  = errors.New("invalid pagination")
	ErrEmployeeNotFound   = errors.New("employee not found")
	ErrSelfRoleChange     = errors.New("self role change")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidState       = errors.New("invalid account state")
)
