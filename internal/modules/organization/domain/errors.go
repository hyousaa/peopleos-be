package domain

import "errors"

var (
	ErrDepartmentNotFound = errors.New("department not found")
	ErrDepartmentExists   = errors.New("department exists")
	ErrDepartmentInUse    = errors.New("department in use")
	ErrDepartmentCycle    = errors.New("department cycle")
	ErrPositionNotFound   = errors.New("position not found")
	ErrPositionExists     = errors.New("position exists")
	ErrPositionInUse      = errors.New("position in use")
	ErrEmployeeNotFound   = errors.New("employee not found")
	ErrInvalidName        = errors.New("invalid name")
)
