package engine_test

import (
	"context"
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestIntegrationAPIKeyStoredHashed(t *testing.T) {
	env := newIntegrationEnv(t)

	rec := env.do(http.MethodPost, "/apis/web/v1/user/apikeys", `{"label":"created-key"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
	created := decodeResponse[dto.CreatedApiKey](t, rec)
	require.NotEmpty(t, created.Key)

	var stored string
	require.NoError(t, env.store.QueryRow(`SELECT key FROM api_keys WHERE id = ?`, created.ID).Scan(&stored))
	assert.NotEqual(t, created.Key, stored)
	assert.Len(t, stored, 64)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{64}$`), stored)

	ctx := context.Background()
	owner, err := env.store.GetUserByApiKey(ctx, stored)
	require.NoError(t, err)
	require.NotNil(t, owner)
	assert.Equal(t, env.user.ID, owner.ID)

	rawOwner, err := env.store.GetUserByApiKey(ctx, created.Key)
	require.NoError(t, err)
	assert.Nil(t, rawOwner)
}

func TestIntegrationAuthLifecycle(t *testing.T) {
	env := newIntegrationEnv(t)

	rec := env.login(t, integrationUsername, integrationPassword)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, "koito_session", cookies[0].Name)
	session := cookies[0].Value
	require.NotEmpty(t, session)

	rec = env.doWithSession(session, http.MethodPatch, "/apis/web/v1/user", `{"username":"new","password":"supersecret"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.doWithSession(session, http.MethodGet, "/apis/web/v1/user", "")
	require.Equal(t, http.StatusOK, rec.Code)
	me := decodeResponse[dto.User](t, rec)
	assert.Equal(t, "new", me.Username)

	rec = env.login(t, integrationUsername, integrationPassword)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = env.doWithSession(
		session,
		http.MethodPatch,
		"/apis/web/v1/user",
		`{"username":"`+integrationUsername+`","password":"`+integrationPassword+`"}`,
	)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.doWithSession(session, http.MethodPost, "/apis/web/v1/user/apikeys", `{"label":"testing"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
	created := decodeResponse[dto.CreatedApiKey](t, rec)
	require.NotEmpty(t, created.Key)

	rec = env.doWithAPIKey(created.Key, http.MethodGet, "/apis/listenbrainz/1/validate-token", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	validate := decodeResponse[handlers.LbzValidateResponse](t, rec)
	assert.Equal(t, handlers.LbzValidateResponse{
		Code:     http.StatusOK,
		Message:  "Token valid.",
		Valid:    true,
		UserName: integrationUsername,
	}, validate)

	rec = env.doWithSession(
		session,
		http.MethodPatch,
		"/apis/web/v1/user/apikeys/"+itoa32(created.ID),
		`{"label":"well tested"}`,
	)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.doWithSession(session, http.MethodGet, "/apis/web/v1/user/apikeys", "")
	require.Equal(t, http.StatusOK, rec.Code)
	keys := decodeResponse[[]dto.ApiKey](t, rec)
	require.GreaterOrEqual(t, len(keys), 2)
	var updated dto.ApiKey
	found := false
	for _, key := range keys {
		if key.ID == created.ID {
			updated = key
			found = true
		}
	}
	require.True(t, found)
	assert.Equal(t, "well tested", updated.Label)

	rec = env.doWithSession(session, http.MethodPost, "/apis/web/v1/logout", "")
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.doWithSession(session, http.MethodPost, "/apis/web/v1/user/apikeys", `{"label":"testing"}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestIntegrationValidateToken(t *testing.T) {
	env := newIntegrationEnv(t)

	rec := env.doWithAPIKey(env.apiKey, http.MethodGet, "/apis/listenbrainz/1/validate-token", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	actual := decodeResponse[handlers.LbzValidateResponse](t, rec)
	assert.Equal(t, handlers.LbzValidateResponse{
		Code:     http.StatusOK,
		Message:  "Token valid.",
		Valid:    true,
		UserName: integrationUsername,
	}, actual)

	rec = env.doWithAPIKey("thisisasuperinvalidtoken", http.MethodGet, "/apis/listenbrainz/1/validate-token", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = env.doAnonymous(http.MethodGet, "/apis/listenbrainz/1/validate-token", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestIntegrationLoginGate(t *testing.T) {
	prev := cfg.LoginGate()
	t.Cleanup(func() { cfg.SetLoginGate(prev) })

	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.doWithAPIKey(env.apiKey, http.MethodDelete, "/apis/web/v1/artist/1", "")
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.doAnonymous(http.MethodGet, "/apis/web/v1/artist/3", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artist := decodeResponse[dto.Artist](t, rec)
	assert.Equal(t, "ネクライトーキー", artist.Name)

	cfg.SetLoginGate(true)

	rec = env.doAnonymous(http.MethodGet, "/apis/web/v1/artist/3", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = env.doWithAPIKey(env.apiKey, http.MethodGet, "/apis/web/v1/artist/3", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artist = decodeResponse[dto.Artist](t, rec)
	assert.Equal(t, "ネクライトーキー", artist.Name)
}
