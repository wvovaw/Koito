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

// SingleUserID is the fixed owner ID of the single-user Koito installation.
// The backend intentionally has no multi-user isolation: user_id columns remain
// for credentials, listen deletion and export ownership, while catalog/feed/
// stats reads are installation-wide. Background writes (imports) must use this
// ID instead of hardcoding 1.
const SingleUserID int32 = 1

type User struct {
	ID       int32    `json:"id"`
	Username string   `json:"username"`
	Role     UserRole `json:"role"` // 'admin' | 'user'
	Password []byte   `json:"-"`
}

type ApiKey struct {
	ID int32 `json:"id"`
	// Key is populated with the raw key only in the create response; list
	// responses carry metadata and never expose the key or its stored hash.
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
