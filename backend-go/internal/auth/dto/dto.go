package dto

import (
	"lefit/backend/internal/terms"
	"time"
)

type RegisterRequest struct {
	Confirmations terms.Versions `json:"confirmations"`
	Username      string         `json:"username" validate:"required,min=3,max=32"`
	Email         string         `json:"email" validate:"required,email,max=191"`
	Password      string         `json:"password" validate:"required,min=8,max=72"`
}

type LoginRequest struct {
	UsernameOrEmail string `json:"usernameOrEmail" validate:"required,max=191"`
	Password        string `json:"password" validate:"required"`
}

type UserView struct {
	Pending  terms.Versions `json:"pending_confirmations,omitempty"`
	ID       uint64         `json:"id"`
	Username string         `json:"username"`
	Email    string         `json:"email"`
	Role     string         `json:"role"`
}

type LoginResult struct {
	AccessToken      string
	ExpiresIn        int64
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             *UserView
}

type RefreshResult struct {
	AccessToken      string
	ExpiresIn        int64
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             *UserView
}
