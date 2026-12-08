package domain

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidResetToken  = errors.New("invalid reset token")
	ErrAccountExists      = errors.New("account exists")
	ErrRoleNotFound       = errors.New("role not found")
	ErrRoleInactive       = errors.New("role inactive")
	ErrInvalidPagination  = errors.New("invalid pagination")
	ErrEmployeeNotFound   = errors.New("employee not found")
)
