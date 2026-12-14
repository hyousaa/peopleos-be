package domain

import "errors"

var (
	ErrEmployeeNotFound      = errors.New("employee not found")
	ErrEmployeeExists        = errors.New("employee exists")
	ErrDepartmentNotFound    = errors.New("department not found")
	ErrPositionNotFound      = errors.New("position not found")
	ErrManagerNotFound       = errors.New("manager not found")
	ErrForbidden             = errors.New("forbidden")
	ErrInvalidEmployeeInput  = errors.New("invalid employee input")
	ErrFieldNotAllowed       = errors.New("field is not open to change requests")
	ErrInvalidFieldValue     = errors.New("field value is invalid")
	ErrWorkflowNotConfigured = errors.New("no active Employee change workflow")
	ErrInstanceNotFound      = errors.New("workflow instance not found")
)
