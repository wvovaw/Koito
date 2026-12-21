package models

import (
	"time"

	"github.com/google/uuid"
)

type UserRole string

const (
	UserRoleUser  UserRole = "user"
	UserRoleAdmin UserRole = "admin"
)

const SingleUserID int32 = 1

type User struct {
	ID       int32    `json:"id"`
	Username string   `json:"username"`
	Role     UserRole `json:"role"`
	Password []byte   `json:"-"`
}

type ApiKey struct {
	ID        int32     `json:"id"`
	Key       string    `json:"key,omitempty"`
	Label     string    `json:"label"`
	UserID    int32     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID         uuid.UUID
	UserID     int32
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Persistent bool
}
