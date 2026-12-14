package domain

import (
	"time"

	"github.com/google/uuid"
)

type Employee struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Number       string
	WorkEmail    string
	FullName     string
	DepartmentID uuid.UUID
	PositionID   uuid.UUID
	ManagerID    *uuid.UUID
	UserID       *uuid.UUID
	Status       string
	HiredOn      time.Time
}

type Filter struct {
	DepartmentID *uuid.UUID
	Status       string
	Query        string
	Page         int
	PerPage      int
}

// Scope narrows what the caller may read. All is the tenant scope; OwnEmployeeID
// covers the own scope; ManagedBy widens the department scope to the departments
// that employee manages.
type Scope struct {
	All           bool
	OwnEmployeeID *uuid.UUID
	ManagedBy     *uuid.UUID
}

type HistoryEntry struct {
	Action      string
	ActorUserID *uuid.UUID
	OccurredAt  time.Time
	Before      []byte
	After       []byte
}
