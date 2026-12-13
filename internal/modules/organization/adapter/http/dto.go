package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/organization/domain"
)

type DepartmentDTO struct {
	ID                uuid.UUID  `json:"id"`
	Name              string     `json:"name"`
	ParentID          *uuid.UUID `json:"parent_id"`
	ManagerEmployeeID *uuid.UUID `json:"manager_employee_id"`
}

type PositionDTO struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

type DepartmentListResponse struct {
	Data []DepartmentDTO `json:"data"`
}

type PositionListResponse struct {
	Data []PositionDTO `json:"data"`
}

type OrganisationTreeResponse struct {
	Departments []DepartmentDTO `json:"departments"`
	Positions   []PositionDTO   `json:"positions"`
}

type CreateDepartmentRequest struct {
	Name     string  `json:"name" binding:"required"`
	ParentID *string `json:"parent_id"`
}

type UpdateDepartmentRequest struct {
	Name              *string `json:"name"`
	ParentID          *string `json:"parent_id"`
	ManagerEmployeeID *string `json:"manager_employee_id"`
}

type CreatePositionRequest struct {
	Title string `json:"title" binding:"required"`
}

type UpdatePositionRequest struct {
	Title *string `json:"title"`
}

func departmentDTO(department domain.Department) DepartmentDTO {
	return DepartmentDTO{
		ID:                department.ID,
		Name:              department.Name,
		ParentID:          department.ParentID,
		ManagerEmployeeID: department.ManagerEmployeeID,
	}
}

func positionDTO(position domain.Position) PositionDTO {
	return PositionDTO{ID: position.ID, Title: position.Title}
}
