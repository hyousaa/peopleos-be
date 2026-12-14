package httpadapter

import (
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/leave/domain"
)

type SubmitRequest struct {
	LeaveTypeID uuid.UUID `json:"leave_type_id" binding:"required"`
	StartDate   string    `json:"start_date" binding:"required"`
	EndDate     string    `json:"end_date" binding:"required"`
}

type BalanceDTO struct {
	LeaveTypeID uuid.UUID `json:"leave_type_id"`
	Name        string    `json:"name"`
	Remaining   float64   `json:"remaining"`
}

type BalanceListResponse struct {
	Data []BalanceDTO `json:"data"`
}

type HistoryItemDTO struct {
	InstanceID  uuid.UUID `json:"id"`
	LeaveTypeID uuid.UUID `json:"leave_type_id"`
	StartDate   string    `json:"start_date"`
	EndDate     string    `json:"end_date"`
	Days        float64   `json:"days"`
	Status      string    `json:"status"`
}

type HistoryResponse struct {
	Data []HistoryItemDTO `json:"data"`
}

func historyDTO(item domain.HistoryItem) HistoryItemDTO {
	return HistoryItemDTO{
		InstanceID: item.InstanceID, LeaveTypeID: item.LeaveTypeID,
		StartDate: item.StartDate, EndDate: item.EndDate, Days: item.Days, Status: item.Status,
	}
}
