package domain

import (
	"errors"

	"github.com/google/uuid"
)

var ErrForbidden = errors.New("no dashboard section is available to this caller")

type Scope struct {
	All       bool
	Own       bool
	Employee  uuid.UUID
	ManagedBy *uuid.UUID
}

type Summary struct {
	Headcount        *int
	DepartmentID     *uuid.UUID
	PendingApprovals *int
	RequestsByStatus map[string]int
}
