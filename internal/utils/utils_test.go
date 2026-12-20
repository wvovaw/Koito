package utils_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/utils"
)

func TestRemoveNonAscii(t *testing.T) {
	expected := [][]string{
		{"test1", "test2"}, {"test1", "test2"},
		{"ネクライトーキー", "NECRY TALKIE"}, {"NECRY TALKIE"},
		{"BFY#& cn&W,KE|"}, {"BFY#& cn&W,KE|"},
		{"もっさ"}, {},
	}

	for i := 0; i < len(expected)/2; i = i + 2 {
		r := utils.RemoveNonAscii(expected[i])
		assert.EqualValues(t, expected[i+1], r)
	}
}

func TestUniqueIgnoringCase(t *testing.T) {
	expected := [][]string{
		{"Necry Talkie", "NECRY TALKIE"}, {"Necry Talkie"},
		{"ネクライトーキー", "NECRY TALKIE"}, {"ネクライトーキー", "NECRY TALKIE"},
		{"BFY#& cn&W,KE|"}, {"BFY#& cn&W,KE|"},
		{"もっさ"}, {"もっさ"},
	}

	for i := 0; i < len(expected)/2; i = i + 2 {
		r := utils.UniqueIgnoringCase(expected[i])
		assert.EqualValues(t, expected[i+1], r)
	}
}

func TestRemoveInBoth(t *testing.T) {
	expected := [][]string{
		{"Necry Talkie", "NECRY TALKIE"}, {"Necry Talkie"}, {"NECRY TALKIE"},
		{"ネクライトーキー", "NECRY TALKIE"}, {"ネクライトーキー", "NECRY TALKIE"}, {},
		{"BFY#& cn&W,KE|", "bleh"}, {"BFY#& cn&W,KE|"}, {"bleh"},
	}

	for i := 0; i < len(expected)/3; i = i + 3 {
		r := utils.RemoveInBoth(expected[i], expected[i+1])
		assert.EqualValues(t, expected[i+2], r)
	}
}

func TestWriteError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		message  string
		code     int
		wantBody string
	}{
		{
			name:     "simple message",
			message:  "invalid request",
			code:     http.StatusBadRequest,
			wantBody: "{\"error\":\"invalid request\"}\n",
		},
		{
			name:     "empty message",
			message:  "",
			code:     http.StatusInternalServerError,
			wantBody: "{\"error\":\"\"}\n",
		},
		{
			name:     "special characters and unicode",
			message:  "quote \" backslash \\ newline \n tab \t html <>& unicode привет",
			code:     http.StatusTooManyRequests,
			wantBody: `{"error":"quote \" backslash \\ newline \n tab \t html \u003c\u003e\u0026 unicode привет"}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			utils.WriteError(rec, tt.message, tt.code)

			body := rec.Body.String()
			assert.Equal(t, tt.code, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tt.wantBody, body)
			assert.True(t, strings.HasSuffix(body, "\n"))
			assert.Equal(t, 1, strings.Count(body, "\n"))

			var decoded map[string]string
			require.NoError(t, json.Unmarshal([]byte(body), &decoded))
			assert.Equal(t, map[string]string{"error": tt.message}, decoded)
		})
	}
}
