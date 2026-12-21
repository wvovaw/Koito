package dto_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestErrorResponse(t *testing.T) {
	t.Run("from message", func(t *testing.T) {
		got := dto.ErrorFromMessage(`quote " and \ slash`)
		body, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `{"error":"quote \" and \\ slash"}`, string(body))

		var decoded map[string]string
		require.NoError(t, json.Unmarshal(body, &decoded))
		assert.Equal(t, `quote " and \ slash`, decoded["error"])
	})

	t.Run("from error", func(t *testing.T) {
		got := dto.MapError(errors.New("not found"))
		assert.Equal(t, dto.ErrorResponse{Error: "not found"}, got)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `{"error":"not found"}`, string(body))
	})

	t.Run("nil error", func(t *testing.T) {
		assert.Equal(t, dto.ErrorResponse{}, dto.MapError(nil))
	})
}
