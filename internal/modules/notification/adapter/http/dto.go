package httpadapter

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/modules/notification/domain"
)

type NotificationDTO struct {
	ID        uuid.UUID       `json:"id"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

type ListResponse struct {
	Data []NotificationDTO `json:"data"`
	Meta Meta              `json:"meta"`
}

type Meta struct {
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
}

func notificationDTO(notification domain.Notification) NotificationDTO {
	return NotificationDTO{
		ID: notification.ID, Kind: notification.Kind, Payload: notification.Payload,
		ReadAt: notification.ReadAt, CreatedAt: notification.CreatedAt,
	}
}
