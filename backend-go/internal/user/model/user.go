package model

import "time"

const (
	StatusDisabled int8 = 0
	StatusActive   int8 = 1
)

type User struct {
	ID           uint64    `gorm:"primaryKey"`
	Username     string    `gorm:"column:username"`
	Email        string    `gorm:"column:email"`
	PasswordHash string    `gorm:"column:password_hash"`
	Status       int8      `gorm:"column:status"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
	Roles        []Role    `gorm:"many2many:user_roles;"`
}

func (User) TableName() string { return "users" }

func (u *User) RoleCode() string {
	if len(u.Roles) == 0 {
		return "USER"
	}
	return u.Roles[0].Code
}

type Role struct {
	ID        uint64    `gorm:"primaryKey"`
	Code      string    `gorm:"column:code"`
	Name      string    `gorm:"column:name"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (Role) TableName() string { return "roles" }
