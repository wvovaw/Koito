package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func newAPIKeyTestStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	return store
}

func newAPIKeyTestRouter(store db.UserStore) http.Handler {
	auth := newHandlerAuthService(store)
	r := chi.NewRouter()
	r.Get("/user/apikeys", handlers.GetApiKeysHandler(auth))
	r.Post("/user/apikeys", handlers.GenerateApiKeyHandler(auth))
	r.Patch("/user/apikeys/{id}", handlers.UpdateApiKeyLabelHandler(auth))
	r.Delete("/user/apikeys/{id}", handlers.DeleteApiKeyHandler(auth))
	return r
}

func newAPIKeyTestUser(t *testing.T, store *sqlite.Sqlite, username string) *models.User {
	t.Helper()
	u, err := store.SaveUser(context.Background(), db.SaveUserOpts{
		Username: username,
		Password: "password123",
	})
	require.NoError(t, err)
	return u
}

func newAPIKeyTestKey(t *testing.T, store *sqlite.Sqlite, userID int32, rawKey, label string) *models.ApiKey {
	t.Helper()
	k, err := store.SaveApiKey(context.Background(), db.SaveApiKeyOpts{
		UserID: userID,
		Key:    application.HashAPIKey(rawKey),
		Label:  label,
	})
	require.NoError(t, err)
	return k
}

// apiKeyRequest sends the request with the given user in the context; userID 0
// means no authenticated user.
func apiKeyRequest(r http.Handler, userID int32, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != 0 {
		req = requestAsUser(req, userID)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

type failingUserStore struct {
	db.UserStore
	err error
}

func (s failingUserStore) SaveApiKey(_ context.Context, _ db.SaveApiKeyOpts) (*models.ApiKey, error) {
	return nil, s.err
}

func (s failingUserStore) GetApiKeysByUserID(_ context.Context, _ int32) ([]models.ApiKey, error) {
	return nil, s.err
}

func (s failingUserStore) UpdateApiKeyLabel(_ context.Context, _ db.UpdateApiKeyLabelOpts) error {
	return s.err
}

func (s failingUserStore) DeleteApiKey(_ context.Context, _, _ int32) error {
	return s.err
}

func TestGenerateApiKeyHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, 0, http.MethodPost, "/user/apikeys", `{"label":"laptop"}`)
		require.Equal(t, http.StatusUnauthorized, rec.Code)

		count, err := store.Count(`SELECT COUNT(*) FROM api_keys`)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("rejects invalid payload", func(t *testing.T) {
		cases := []struct {
			name string
			body string
		}{
			{name: "empty body", body: ""},
			{name: "malformed json", body: `{"label":`},
			{name: "missing label", body: `{}`},
			{name: "empty label", body: `{"label":""}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAPIKeyTestStore(t)
				user := newAPIKeyTestUser(t, store, "alice")
				r := newAPIKeyTestRouter(store)

				rec := apiKeyRequest(r, user.ID, http.MethodPost, "/user/apikeys", tc.body)
				require.Equal(t, http.StatusBadRequest, rec.Code)

				count, err := store.Count(`SELECT COUNT(*) FROM api_keys`)
				require.NoError(t, err)
				assert.Zero(t, count)
			})
		}
	})

	t.Run("creates and persists api key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodPost, "/user/apikeys", `{"label":"laptop"}`)
		require.Equal(t, http.StatusCreated, rec.Code)

		var got models.ApiKey
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
		assert.Positive(t, got.ID)
		assert.Len(t, got.Key, 48)
		assert.Equal(t, "laptop", got.Label)
		assert.Equal(t, user.ID, got.UserID)
		assert.False(t, got.CreatedAt.IsZero())

		var storedKey string
		require.NoError(t, store.QueryRow(`SELECT key FROM api_keys WHERE id = ?`, got.ID).Scan(&storedKey))
		assert.Equal(t, application.HashAPIKey(got.Key), storedKey)
		assert.NotEqual(t, got.Key, storedKey)

		owner, err := store.GetUserByApiKey(context.Background(), storedKey)
		require.NoError(t, err)
		require.NotNil(t, owner)
		assert.Equal(t, user.ID, owner.ID)

		rawOwner, err := store.GetUserByApiKey(context.Background(), got.Key)
		require.NoError(t, err)
		assert.Nil(t, rawOwner)

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, got.ID, keys[0].ID)
		assert.Empty(t, keys[0].Key)
		assert.Equal(t, got.Label, keys[0].Label)
		assert.Equal(t, got.UserID, keys[0].UserID)
		assert.True(t, got.CreatedAt.Equal(keys[0].CreatedAt))
	})

	t.Run("store error returns 500", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(failingUserStore{UserStore: store, err: errors.New("store failure")})

		rec := apiKeyRequest(r, user.ID, http.MethodPost, "/user/apikeys", `{"label":"laptop"}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to save api key")

		count, err := store.Count(`SELECT COUNT(*) FROM api_keys`)
		require.NoError(t, err)
		assert.Zero(t, count)
	})
}

func TestGetApiKeysHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		newAPIKeyTestKey(t, store, user.ID, "alice-key", "laptop")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, 0, http.MethodGet, "/user/apikeys", "")
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("returns only current user keys", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		alice := newAPIKeyTestUser(t, store, "alice")
		bob := newAPIKeyTestUser(t, store, "bob")
		first := newAPIKeyTestKey(t, store, alice.ID, "alice-key-1", "laptop")
		second := newAPIKeyTestKey(t, store, alice.ID, "alice-key-2", "desktop")
		newAPIKeyTestKey(t, store, bob.ID, "bob-key-1", "phone")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, alice.ID, http.MethodGet, "/user/apikeys", "")
		require.Equal(t, http.StatusOK, rec.Code)

		rawBody := rec.Body.String()
		assert.NotContains(t, rawBody, `"key"`)
		var keys []models.ApiKey
		require.NoError(t, json.Unmarshal([]byte(rawBody), &keys))
		require.Len(t, keys, 2)

		byID := make(map[int32]models.ApiKey, len(keys))
		for _, k := range keys {
			byID[k.ID] = k
		}
		gotFirst, ok := byID[first.ID]
		require.True(t, ok)
		assert.Empty(t, gotFirst.Key)
		assert.Equal(t, first.Label, gotFirst.Label)
		assert.Equal(t, alice.ID, gotFirst.UserID)

		gotSecond, ok := byID[second.ID]
		require.True(t, ok)
		assert.Empty(t, gotSecond.Key)
		assert.Equal(t, second.Label, gotSecond.Label)
		assert.Equal(t, alice.ID, gotSecond.UserID)
	})

	t.Run("store error returns 500", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(failingUserStore{UserStore: store, err: errors.New("store failure")})

		rec := apiKeyRequest(r, user.ID, http.MethodGet, "/user/apikeys", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to retrieve api keys")
	})
}

func TestUpdateApiKeyLabelHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "old")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, 0, http.MethodPatch, "/user/apikeys/"+itoa(key.ID), `{"label":"new"}`)
		require.Equal(t, http.StatusUnauthorized, rec.Code)

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, "old", keys[0].Label)
	})

	t.Run("rejects invalid id", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodPatch, "/user/apikeys/not-a-number", `{"label":"new"}`)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("rejects invalid payload", func(t *testing.T) {
		cases := []struct {
			name string
			body string
		}{
			{name: "empty body", body: ""},
			{name: "malformed json", body: `{"label":`},
			{name: "missing label", body: `{}`},
			{name: "empty label", body: `{"label":""}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAPIKeyTestStore(t)
				user := newAPIKeyTestUser(t, store, "alice")
				key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "old")
				r := newAPIKeyTestRouter(store)

				rec := apiKeyRequest(r, user.ID, http.MethodPatch, "/user/apikeys/"+itoa(key.ID), tc.body)
				require.Equal(t, http.StatusBadRequest, rec.Code)

				keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
				require.NoError(t, err)
				require.Len(t, keys, 1)
				assert.Equal(t, "old", keys[0].Label)
			})
		}
	})

	t.Run("updates own key label", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "old")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodPatch, "/user/apikeys/"+itoa(key.ID), `{"label":"new label"}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, key.ID, keys[0].ID)
		assert.Equal(t, "new label", keys[0].Label)
	})

	t.Run("returns 404 for foreign key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		alice := newAPIKeyTestUser(t, store, "alice")
		bob := newAPIKeyTestUser(t, store, "bob")
		bobKey := newAPIKeyTestKey(t, store, bob.ID, "bob-key", "bob label")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, alice.ID, http.MethodPatch, "/user/apikeys/"+itoa(bobKey.ID), `{"label":"hijacked"}`)
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Body.String(), `"error":"api key not found"`)

		keys, err := store.GetApiKeysByUserID(context.Background(), bob.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, bobKey.ID, keys[0].ID)
		assert.Equal(t, "bob label", keys[0].Label)
	})

	t.Run("returns 404 for missing key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		alice := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, alice.ID, http.MethodPatch, "/user/apikeys/999999", `{"label":"new"}`)
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Contains(t, rec.Body.String(), `"error":"api key not found"`)
	})

	t.Run("store error returns 500", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "old")
		r := newAPIKeyTestRouter(failingUserStore{UserStore: store, err: errors.New("store failure")})

		rec := apiKeyRequest(r, user.ID, http.MethodPatch, "/user/apikeys/"+itoa(key.ID), `{"label":"new label"}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to update api key label")

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, "old", keys[0].Label)
	})
}

func TestDeleteApiKeyHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "laptop")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, 0, http.MethodDelete, "/user/apikeys/"+itoa(key.ID), "")
		require.Equal(t, http.StatusUnauthorized, rec.Code)

		owner, err := store.GetUserByApiKey(context.Background(), application.HashAPIKey("alice-key"))
		require.NoError(t, err)
		require.NotNil(t, owner)
	})

	t.Run("rejects invalid id", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodDelete, "/user/apikeys/not-a-number", "")
		require.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("deletes own key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "laptop")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodDelete, "/user/apikeys/"+itoa(key.ID), "")
		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		assert.Empty(t, keys)

		owner, err := store.GetUserByApiKey(context.Background(), application.HashAPIKey("alice-key"))
		require.NoError(t, err)
		assert.Nil(t, owner)
	})

	t.Run("returns 404 for foreign key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		alice := newAPIKeyTestUser(t, store, "alice")
		bob := newAPIKeyTestUser(t, store, "bob")
		bobKey := newAPIKeyTestKey(t, store, bob.ID, "bob-key", "bob label")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, alice.ID, http.MethodDelete, "/user/apikeys/"+itoa(bobKey.ID), "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Body.String(), `"error":"api key not found"`)

		keys, err := store.GetApiKeysByUserID(context.Background(), bob.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, bobKey.ID, keys[0].ID)
		owner, err := store.GetUserByApiKey(context.Background(), application.HashAPIKey("bob-key"))
		require.NoError(t, err)
		require.NotNil(t, owner)
		assert.Equal(t, bob.ID, owner.ID)
	})

	t.Run("returns 404 for missing key", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		alice := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, alice.ID, http.MethodDelete, "/user/apikeys/999999", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Contains(t, rec.Body.String(), `"error":"api key not found"`)
	})

	t.Run("store error returns 500", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		key := newAPIKeyTestKey(t, store, user.ID, "alice-key", "laptop")
		r := newAPIKeyTestRouter(failingUserStore{UserStore: store, err: errors.New("store failure")})

		rec := apiKeyRequest(r, user.ID, http.MethodDelete, "/user/apikeys/"+itoa(key.ID), "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "failed to delete api key")

		keys, err := store.GetApiKeysByUserID(context.Background(), user.ID)
		require.NoError(t, err)
		require.Len(t, keys, 1)
		assert.Equal(t, key.ID, keys[0].ID)
	})
}
