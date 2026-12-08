package domain

import "errors"

var (
	ErrRoleExists        = errors.New("role exists")
	ErrRoleInUse         = errors.New("role in use")
	ErrRoleSystem        = errors.New("system role")
	ErrRoleNotFound      = errors.New("role not found")
	ErrInvalidPermission = errors.New("invalid permission")
)
