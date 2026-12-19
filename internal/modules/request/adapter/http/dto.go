package httpadapter

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/request/domain"
)

type SubmitRequest struct {
	DefinitionID uuid.UUID       `json:"definition_id" binding:"required"`
	RequestType  string          `json:"request_type" binding:"required"`
	SubjectID    *uuid.UUID      `json:"subject_employee_id"`
	Payload      json.RawMessage `json:"payload"`
}

type ApproveRequest struct {
	Comment string `json:"comment"`
}

type RejectRequest struct {
	Reason string `json:"reason" binding:"required"`
}

type InstanceDTO struct {
	ID                  uuid.UUID       `json:"id"`
	DefinitionID        uuid.UUID       `json:"definition_id"`
	VersionID           uuid.UUID       `json:"version_id"`
	RequestType         string          `json:"request_type"`
	RequesterEmployeeID uuid.UUID       `json:"requester_employee_id"`
	SubjectEmployeeID   *uuid.UUID      `json:"subject_employee_id"`
	Status              string          `json:"status"`
	Payload             json.RawMessage `json:"payload"`
	CreatedAt           time.Time       `json:"created_at"`
}

type TaskDTO struct {
	ID         uuid.UUID `json:"id"`
	InstanceID uuid.UUID `json:"instance_id"`
	StepOrder  int       `json:"step_order"`
	Status     string    `json:"status"`
	Version    int       `json:"version"`
}

type PendingTaskDTO struct {
	TaskDTO
	RequestType   string     `json:"request_type"`
	Requester     uuid.UUID  `json:"requester_employee_id"`
	RequesterName string     `json:"requester_name"`
	Subject       *uuid.UUID `json:"subject_employee_id"`
	CreatedAt     time.Time  `json:"created_at"`
}

type TransitionDTO struct {
	Action      string          `json:"action"`
	ActorUserID *uuid.UUID      `json:"actor_user_id"`
	OccurredAt  time.Time       `json:"occurred_at"`
	After       json.RawMessage `json:"after"`
}

type InstanceListResponse struct {
	Data []InstanceDTO `json:"data"`
	Meta Meta          `json:"meta"`
}

type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

type PendingListResponse struct {
	Data []PendingTaskDTO `json:"data"`
}

type DetailResponse struct {
	Request InstanceDTO     `json:"request"`
	History []TransitionDTO `json:"history"`
}

func instanceDTO(instance domain.Instance) InstanceDTO {
	return InstanceDTO{
		ID: instance.ID, DefinitionID: instance.DefinitionID, VersionID: instance.VersionID,
		RequestType: instance.RequestType, RequesterEmployeeID: instance.RequesterEmployeeID,
		SubjectEmployeeID: instance.SubjectEmployeeID, Status: instance.Status,
		Payload: instance.Payload, CreatedAt: instance.CreatedAt,
	}
}

func taskDTO(task domain.Task) TaskDTO {
	return TaskDTO{ID: task.ID, InstanceID: task.InstanceID, StepOrder: task.StepOrder, Status: task.Status, Version: task.Version}
}
