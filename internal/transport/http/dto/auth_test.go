package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/models"
)

func TestMapUserJSON(t *testing.T) {
	created := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	src := &models.User{
		ID:       7,
		Username: "alice",
		Role:     models.UserRoleAdmin,
		Password: []byte("secret-hash"),
	}

	got := MapUser(src)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":7,"username":"alice","role":"admin"}`, string(raw))
	assert.NotContains(t, string(raw), "secret-hash")

	assert.Equal(t, User{}, MapUser(nil))

	t.Run("api key metadata omits key and storage fields", func(t *testing.T) {
		key := models.ApiKey{
			ID:        3,
			Key:       "raw-secret",
			Label:     "laptop",
			UserID:    7,
			CreatedAt: created,
		}
		raw, err := json.Marshal(MapApiKey(key))
		require.NoError(t, err)
		assert.JSONEq(t, `{"id":3,"label":"laptop","user_id":7,"created_at":"2024-05-06T07:08:09Z"}`, string(raw))
		assert.NotContains(t, string(raw), "raw-secret")

		raw, err = json.Marshal(MapApiKeys([]models.ApiKey{key}))
		require.NoError(t, err)
		assert.JSONEq(t, `[{"id":3,"label":"laptop","user_id":7,"created_at":"2024-05-06T07:08:09Z"}]`, string(raw))
	})

	t.Run("created api key includes key once", func(t *testing.T) {
		key := &models.ApiKey{
			ID:        4,
			Key:       "once-only",
			Label:     "desktop",
			UserID:    7,
			CreatedAt: created,
		}
		raw, err := json.Marshal(MapCreatedApiKey(key))
		require.NoError(t, err)
		assert.JSONEq(t, `{"id":4,"key":"once-only","label":"desktop","user_id":7,"created_at":"2024-05-06T07:08:09Z"}`, string(raw))
	})
}
