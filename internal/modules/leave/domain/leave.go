package domain

import "github.com/google/uuid"

type LeaveType struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Name       string
	AnnualDays float64
}

type Balance struct {
	LeaveTypeID uuid.UUID
	Name        string
	Remaining   float64
}

type HistoryItem struct {
	InstanceID  uuid.UUID
	LeaveTypeID uuid.UUID
	StartDate   string
	EndDate     string
	Days        float64
	Status      string
}

type RequestInput struct {
	LeaveTypeID uuid.UUID
	StartDate   string
	EndDate     string
}
