package domain

import "errors"

var (
	ErrEmployeeNotFound     = errors.New("employee not found")
	ErrEmployeeExists       = errors.New("employee exists")
	ErrDepartmentNotFound   = errors.New("department not found")
	ErrPositionNotFound     = errors.New("position not found")
	ErrManagerNotFound      = errors.New("manager not found")
	ErrForbidden            = errors.New("forbidden")
	ErrInvalidEmployeeInput = errors.New("invalid employee input")
)
