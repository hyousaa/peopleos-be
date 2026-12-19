package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	StatusSubmitted = "submitted"
	StatusInReview  = "in_review"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"

	TaskPending  = "pending"
	TaskApproved = "approved"
	TaskRejected = "rejected"
)

type Instance struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	DefinitionID        uuid.UUID
	VersionID           uuid.UUID
	RequestType         string
	RequesterEmployeeID uuid.UUID
	SubjectEmployeeID   *uuid.UUID
	Status              string
	Payload             json.RawMessage
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Task struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	InstanceID         uuid.UUID
	StepOrder          int
	ApproverEmployeeID uuid.UUID
	Status             string
	Version            int
	DecidedAt          *time.Time
}

type PendingTask struct {
	Task
	RequestType   string
	Requester     uuid.UUID
	RequesterName string
	Subject       *uuid.UUID
	CreatedAt     time.Time
}

type Transition struct {
	Action      string
	ActorUserID *uuid.UUID
	OccurredAt  time.Time
	After       json.RawMessage
}

type Step struct {
	Order int
	Rule  string
}

type Version struct {
	ID    uuid.UUID
	Steps []Step
}

type EmployeeRef struct {
	ID        uuid.UUID
	ManagerID *uuid.UUID
	Status    string
}

type Filter struct {
	Status      string
	RequestType string
	Page        int
	PerPage     int
}

type Scope struct {
	All           bool
	OwnEmployeeID *uuid.UUID
	ManagedBy     *uuid.UUID
}
