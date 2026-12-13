package domain

import (
	"time"

	"github.com/google/uuid"
)

type Department struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	Name              string
	ParentID          *uuid.UUID
	ManagerEmployeeID *uuid.UUID
	DeletedAt         *time.Time
}

type Position struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Title     string
	DeletedAt *time.Time
}

type Tree struct {
	Departments []Department
	Positions   []Position
}
