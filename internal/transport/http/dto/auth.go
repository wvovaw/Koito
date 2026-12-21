package dto

import (
	"time"

	"github.com/gabehf/koito/internal/models"
)

type User struct {
	ID       int32  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type ApiKey struct {
	ID        int32     `json:"id"`
	Label     string    `json:"label"`
	UserID    int32     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type CreatedApiKey struct {
	ID        int32     `json:"id"`
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	UserID    int32     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func MapUser(src *models.User) User {
	if src == nil {
		return User{}
	}
	return User{
		ID:       src.ID,
		Username: src.Username,
		Role:     string(src.Role),
	}
}

func MapApiKey(src models.ApiKey) ApiKey {
	return ApiKey{
		ID:        src.ID,
		Label:     src.Label,
		UserID:    src.UserID,
		CreatedAt: src.CreatedAt,
	}
}

func MapApiKeys(src []models.ApiKey) []ApiKey {
	return mapSlice(src, MapApiKey)
}

func MapCreatedApiKey(src *models.ApiKey) CreatedApiKey {
	if src == nil {
		return CreatedApiKey{}
	}
	return CreatedApiKey{
		ID:        src.ID,
		Key:       src.Key,
		Label:     src.Label,
		UserID:    src.UserID,
		CreatedAt: src.CreatedAt,
	}
}
