package httpadapter

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/employee/domain"
)

type CreateEmployeeRequest struct {
	EmployeeNumber string  `json:"employee_number" binding:"required"`
	WorkEmail      string  `json:"work_email" binding:"required"`
	FullName       string  `json:"full_name" binding:"required"`
	DepartmentID   string  `json:"department_id" binding:"required"`
	PositionID     string  `json:"position_id" binding:"required"`
	ManagerID      *string `json:"manager_id"`
	UserID         *string `json:"user_id"`
	Status         string  `json:"status"`
	HiredOn        string  `json:"hired_on" binding:"required"`
}

type ChangeRequest struct {
	Field    string          `json:"field" binding:"required"`
	NewValue json.RawMessage `json:"new_value" binding:"required"`
}

type EmployeeDTO struct {
	ID             uuid.UUID  `json:"id"`
	EmployeeNumber string     `json:"employee_number"`
	WorkEmail      string     `json:"work_email"`
	FullName       string     `json:"full_name"`
	DepartmentID   uuid.UUID  `json:"department_id"`
	PositionID     uuid.UUID  `json:"position_id"`
	ManagerID      *uuid.UUID `json:"manager_id"`
	UserID         *uuid.UUID `json:"user_id"`
	Status         string     `json:"status"`
	HiredOn        string     `json:"hired_on"`
}

type EmployeeListResponse struct {
	Data []EmployeeDTO `json:"data"`
	Meta Meta          `json:"meta"`
}

type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

type HistoryEntryDTO struct {
	Action      string          `json:"action"`
	ActorUserID *uuid.UUID      `json:"actor_user_id"`
	OccurredAt  time.Time       `json:"occurred_at"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
}

type HistoryResponse struct {
	Data []HistoryEntryDTO `json:"data"`
}

func employeeDTO(employee domain.Employee) EmployeeDTO {
	return EmployeeDTO{
		ID:             employee.ID,
		EmployeeNumber: employee.Number,
		WorkEmail:      employee.WorkEmail,
		FullName:       employee.FullName,
		DepartmentID:   employee.DepartmentID,
		PositionID:     employee.PositionID,
		ManagerID:      employee.ManagerID,
		UserID:         employee.UserID,
		Status:         employee.Status,
		HiredOn:        employee.HiredOn.Format("2006-01-02"),
	}
}
