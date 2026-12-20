package handlers_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gabehf/koito/engine"
	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "koito-handlers-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp config dir: %v\n", err)
		os.Exit(1)
	}
	getenv := func(key string) string {
		if key == cfg.CONFIG_DIR_ENV {
			return dir
		}
		return ""
	}
	if err := cfg.Load(getenv, "test"); err != nil {
		fmt.Fprintf(os.Stderr, "cfg.Load: %v\n", err)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func clearResetPasswordDB(t *testing.T) {
	t.Helper()
	dir := cfg.ConfigDir()
	files := []string{"koito.db", "koito.db-wal", "koito.db-shm"}
	remove := func() {
		for _, name := range files {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	remove()
	t.Cleanup(remove)
}

func TestResetPassword(t *testing.T) {
	t.Run("no admin user returns error", func(t *testing.T) {
		clearResetPasswordDB(t)
		var out bytes.Buffer

		err := engine.ResetPassword(func(string) string { return "" }, &out, "vTest")
		require.Error(t, err)
		require.Contains(t, err.Error(), "no admin user found")
	})

	t.Run("resets admin password and allows login with new password", func(t *testing.T) {
		clearResetPasswordDB(t)
		const oldPassword = "oldpassword123"

		store, err := sqlite.New(cfg.ConfigDir())
		require.NoError(t, err)
		admin, err := store.SaveUser(context.Background(), db.SaveUserOpts{
			Username: "admin",
			Password: oldPassword,
			Role:     models.UserRoleAdmin,
		})
		require.NoError(t, err)
		store.Close(context.Background())

		var out bytes.Buffer
		require.NoError(t, engine.ResetPassword(func(string) string { return "" }, &out, "vTest"))

		matches := regexp.MustCompile(`New password: ([A-Za-z0-9-]+)`).FindStringSubmatch(out.String())
		require.Len(t, matches, 2, "reset output: %s", out.String())
		newPassword := matches[1]
		require.NotEqual(t, oldPassword, newPassword)

		store, err = sqlite.New(cfg.ConfigDir())
		require.NoError(t, err)
		t.Cleanup(func() { store.Close(context.Background()) })

		updated, err := store.GetUserByUsername(context.Background(), admin.Username)
		require.NoError(t, err)
		require.NotNil(t, updated)
		require.Error(t, bcrypt.CompareHashAndPassword(updated.Password, []byte(oldPassword)))
		require.NoError(t, bcrypt.CompareHashAndPassword(updated.Password, []byte(newPassword)))

		login := func(password string) int {
			body := fmt.Sprintf(`{"username":%q,"password":%q}`, admin.Username, password)
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
			rec := httptest.NewRecorder()
			handlers.LoginHandler(newHandlerAuthService(store)).ServeHTTP(rec, req)
			return rec.Code
		}
		require.Equal(t, http.StatusUnauthorized, login(oldPassword))
		require.Equal(t, http.StatusNoContent, login(newPassword))
	})
}
