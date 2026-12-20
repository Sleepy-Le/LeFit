package dto

import "time"

type UpdateStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=active disabled"`
}

type AdminUserView struct {
	ID        uint64    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
