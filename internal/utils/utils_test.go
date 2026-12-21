package utils_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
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

func TestIDFromString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "lowercases and replaces spaces", in: "Some Artist Name", want: "some-artist-name"},
		{name: "collapses multiple spaces to multiple dashes", in: "A  B", want: "a--b"},
		{name: "preserves punctuation", in: "AC/DC & Co.", want: "ac/dc-&-co."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, utils.IDFromString(tt.in))
		})
	}
}

func TestParseUUIDSlice(t *testing.T) {
	first := uuid.New()
	second := uuid.New()

	got, err := utils.ParseUUIDSlice([]string{first.String(), "not-a-uuid", "", second.String(), first.String()})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{first, second, first}, got)

	empty, err := utils.ParseUUIDSlice(nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestFlattenHelpers(t *testing.T) {
	mbzID := uuid.New()

	artists := []*models.Artist{
		{ID: 1, MbzID: &mbzID, Name: "A", Aliases: []string{"a1", "a2"}},
		{ID: 2, Name: "B", Aliases: []string{"b1"}},
		{ID: 3, MbzID: &uuid.Nil, Name: "C"},
	}
	assert.Equal(t, []uuid.UUID{mbzID}, utils.FlattenArtistMbzIDs(artists))
	assert.Equal(t, []string{"a1", "a2", "b1"}, utils.FlattenArtistNames(artists))
	assert.Equal(t, []int32{1, 2, 3}, utils.FlattenArtistIDs(artists))

	assert.Equal(t, []string{"X", "Y"}, utils.FlattenSimpleArtistNames([]models.SimpleArtist{{ID: 1, Name: "X"}, {ID: 2, Name: "Y"}}))
	assert.Equal(t, []string{"credit1", "credit2"}, utils.FlattenMbzArtistCreditNames([]mbz.MusicBrainzArtistCredit{{Name: "credit1"}, {Name: "credit2"}}))
	assert.Equal(t, []string{"alias1", "alias2"}, utils.FlattenAliases([]models.Alias{{Alias: "alias1"}, {Alias: "alias2"}}))

	assert.Empty(t, utils.FlattenArtistMbzIDs(nil))
	assert.Empty(t, utils.FlattenArtistNames(nil))
	assert.Empty(t, utils.FlattenArtistIDs(nil))
	assert.Empty(t, utils.FlattenSimpleArtistNames(nil))
	assert.Empty(t, utils.FlattenMbzArtistCreditNames(nil))
	assert.Empty(t, utils.FlattenAliases(nil))
}

func TestDateRange(t *testing.T) {
	loc := time.Local
	date := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 0, 0, 0, 0, loc)
	}

	tests := []struct {
		name      string
		week      int
		month     int
		year      int
		wantStart time.Time
		wantEnd   time.Time
		wantErr   string
	}{
		{name: "all zero returns zero range"},
		{name: "invalid month", month: 13, year: 2024, wantErr: "DateRange: invalid month"},
		{name: "invalid week", week: 54, year: 2024, wantErr: "DateRange: invalid week"},
		{name: "month without year", month: 1, wantErr: "DateRange: invalid year"},
		{name: "week without year", week: 1, wantErr: "DateRange: invalid year"},
		{name: "negative year", month: 1, year: -1, wantErr: "DateRange: invalid year"},
		{name: "week and month together", week: 1, month: 1, year: 2024, wantErr: "DateRange: cannot specify both week and month"},
		{
			name:      "whole year",
			year:      2024,
			wantStart: date(2024, time.January, 1),
			wantEnd:   date(2025, time.January, 1),
		},
		{
			name:      "specific month",
			month:     2,
			year:      2024,
			wantStart: date(2024, time.February, 1),
			wantEnd:   date(2024, time.March, 1),
		},
		{
			name:      "specific week",
			week:      2,
			year:      2024,
			wantStart: date(2024, time.January, 8),
			wantEnd:   date(2024, time.January, 15),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, err := utils.DateRange(tt.week, tt.month, tt.year)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				assert.True(t, start.IsZero())
				assert.True(t, end.IsZero())
				return
			}
			require.NoError(t, err)
			assert.True(t, start.Equal(tt.wantStart), "start = %v, want %v", start, tt.wantStart)
			assert.True(t, end.Equal(tt.wantEnd), "end = %v, want %v", end, tt.wantEnd)
		})
	}
}

func TestBeginningOfDay(t *testing.T) {
	zone := time.FixedZone("UTC+5:30", 5*60*60+30*60)
	in := time.Date(2024, time.March, 10, 23, 59, 59, 123456789, zone)
	got := utils.BeginningOfDay(in)
	assert.Equal(t, time.Date(2024, time.March, 10, 0, 0, 0, 0, zone), got)
	assert.Equal(t, zone, got.Location())
}

func TestCopyFile(t *testing.T) {
	t.Run("copies to new destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		dst := filepath.Join(dir, "dst.txt")
		require.NoError(t, os.WriteFile(src, []byte("hello"), 0o644))

		require.NoError(t, utils.CopyFile(src, dst))
		got, err := os.ReadFile(dst)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(got))
	})

	t.Run("replaces existing destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		dst := filepath.Join(dir, "dst.txt")
		require.NoError(t, os.WriteFile(src, []byte("new"), 0o644))
		require.NoError(t, os.WriteFile(dst, []byte("old content"), 0o644))

		require.NoError(t, utils.CopyFile(src, dst))
		got, err := os.ReadFile(dst)
		require.NoError(t, err)
		assert.Equal(t, "new", string(got))
	})

	t.Run("same source and destination is a no-op", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "file.txt")
		require.NoError(t, os.WriteFile(src, []byte("same"), 0o644))

		require.NoError(t, utils.CopyFile(src, src))
		got, err := os.ReadFile(src)
		require.NoError(t, err)
		assert.Equal(t, "same", string(got))
	})

	t.Run("missing source", func(t *testing.T) {
		dir := t.TempDir()
		err := utils.CopyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "dst"))
		require.ErrorContains(t, err, "CopyFile:")
	})

	t.Run("non-regular source", func(t *testing.T) {
		dir := t.TempDir()
		err := utils.CopyFile(dir, filepath.Join(dir, "dst"))
		require.ErrorContains(t, err, "non-regular source")
	})

	t.Run("non-regular destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		require.NoError(t, os.WriteFile(src, []byte("x"), 0o644))

		err := utils.CopyFile(src, dir)
		require.ErrorContains(t, err, "non-regular destination")
	})

	t.Run("missing destination directory", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		require.NoError(t, os.WriteFile(src, []byte("x"), 0o644))

		err := utils.CopyFile(src, filepath.Join(dir, "missing", "dst.txt"))
		require.ErrorContains(t, err, "CopyFile:")
	})
}

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "trims lowercases and collapses whitespace", in: "  The   BEATLES\tNow\n ", want: "the beatles now"},
		{name: "unicode lowercase", in: "  Привет   МИР ", want: "привет мир"},
		{name: "only whitespace", in: " \t\n ", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, utils.NormalizeName(tt.in))
		})
	}
}

func TestUnique(t *testing.T) {
	items := []string{"b", "a", "b", "c", "a", ""}
	utils.Unique(&items)
	assert.Equal(t, []string{"b", "a", "c", ""}, items)

	var empty []string
	utils.Unique(&empty)
	assert.Empty(t, empty)
}

func TestMoveFirstMatchToFront(t *testing.T) {
	tests := []struct {
		name   string
		in     []string
		substr string
		want   []string
	}{
		{name: "empty", in: nil, substr: "x", want: nil},
		{name: "no match", in: []string{"a", "b", "c"}, substr: "x", want: []string{"a", "b", "c"}},
		{name: "already first", in: []string{"a:x", "b", "c"}, substr: ":x", want: []string{"a:x", "b", "c"}},
		{name: "moves first match preserving order of the rest", in: []string{"a", "b:x", "c:x", "d"}, substr: ":x", want: []string{"b:x", "a", "c:x", "d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := append([]string(nil), tt.in...)
			got := utils.MoveFirstMatchToFront(tt.in, tt.substr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, original, tt.in, "input slice must not be mutated")
		})
	}
}

func TestGenerateRandomString(t *testing.T) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-"

	t.Run("zero length", func(t *testing.T) {
		got, err := utils.GenerateRandomString(0)
		require.NoError(t, err)
		assert.Equal(t, "", got)
	})

	t.Run("uses alphabet and requested length", func(t *testing.T) {
		got, err := utils.GenerateRandomString(64)
		require.NoError(t, err)
		require.Len(t, got, 64)
		for _, r := range got {
			assert.Contains(t, alphabet, string(r))
		}
	})

	t.Run("different calls differ", func(t *testing.T) {
		first, err := utils.GenerateRandomString(32)
		require.NoError(t, err)
		second, err := utils.GenerateRandomString(32)
		require.NoError(t, err)
		assert.NotEqual(t, first, second)
	})

	t.Run("negative length returns error", func(t *testing.T) {
		got, err := utils.GenerateRandomString(-1)
		require.ErrorContains(t, err, "negative length")
		assert.Empty(t, got)
	})
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	utils.WriteJSON(rec, http.StatusCreated, map[string]string{"status": "ok"})

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	rec = httptest.NewRecorder()
	utils.WriteJSON(rec, http.StatusNoContent, nil)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, "null\n", rec.Body.String())
}

func TestMoreThanOneString(t *testing.T) {
	assert.False(t, utils.MoreThanOneString())
	assert.False(t, utils.MoreThanOneString("", "", ""))
	assert.False(t, utils.MoreThanOneString("one", "", ""))
	assert.True(t, utils.MoreThanOneString("one", "two"))
	assert.True(t, utils.MoreThanOneString("", "one", "", "two", ""))
}

func TestParseBool(t *testing.T) {
	tests := []struct {
		in        string
		wantValue bool
		wantOK    bool
	}{
		{in: "true", wantValue: true, wantOK: true},
		{in: "TRUE", wantValue: true, wantOK: true},
		{in: "True", wantValue: true, wantOK: true},
		{in: "false", wantValue: false, wantOK: true},
		{in: "FALSE", wantValue: false, wantOK: true},
		{in: "False", wantValue: false, wantOK: true},
		{in: "", wantValue: false, wantOK: false},
		{in: "1", wantValue: false, wantOK: false},
		{in: " true", wantValue: false, wantOK: false},
		{in: "yes", wantValue: false, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(strconv.Quote(tt.in), func(t *testing.T) {
			value, ok := utils.ParseBool(tt.in)
			assert.Equal(t, tt.wantValue, value)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

func requestWithRouteParam(param, value string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/items/1", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(param, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestParseIDParam(t *testing.T) {
	tests := []struct {
		name    string
		param   string
		value   string
		want    int32
		wantErr string
	}{
		{name: "positive", param: "id", value: "42", want: 42},
		{name: "zero", param: "id", value: "0", want: 0},
		{name: "negative", param: "id", value: "-5", want: -5},
		{name: "leading plus", param: "id", value: "+7", want: 7},
		{name: "leading zero", param: "id", value: "007", want: 7},
		{name: "max int32", param: "id", value: "2147483647", want: 2147483647},
		{name: "min int32", param: "id", value: "-2147483648", want: -2147483648},
		{name: "overflow", param: "id", value: "2147483648", wantErr: "ParseIDParam: parameter id must be an integer"},
		{name: "underflow", param: "id", value: "-2147483649", wantErr: "ParseIDParam: parameter id must be an integer"},
		{name: "non numeric", param: "id", value: "abc", wantErr: "ParseIDParam: parameter id must be an integer"},
		{name: "decimal", param: "id", value: "1.5", wantErr: "ParseIDParam: parameter id must be an integer"},
		{name: "leading space", param: "id", value: " 1", wantErr: "ParseIDParam: parameter id must be an integer"},
		{name: "empty value", param: "id", value: "", wantErr: "ParseIDParam: required parameter id not provided"},
		{name: "missing parameter", param: "other", value: "1", wantErr: "ParseIDParam: required parameter id not provided"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := requestWithRouteParam(tt.param, tt.value)
			got, err := utils.ParseIDParam(req, "id")
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				assert.Zero(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func FuzzParseIDParam(f *testing.F) {
	for _, seed := range []string{"1", "0", "-1", "+7", "2147483647", "2147483648", "abc", "", " 1"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		req := requestWithRouteParam("id", raw)
		got, err := utils.ParseIDParam(req, "id")

		want, wantErr := strconv.ParseInt(raw, 10, 32)
		if wantErr != nil {
			require.Error(t, err)
			require.Zero(t, got)
			return
		}
		require.NoError(t, err)
		require.Equal(t, int32(want), got)
	})
}

type decodeBodyPayload struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errReadCloser) Close() error             { return nil }

func TestDecodeBody(t *testing.T) {
	t.Run("valid body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a","count":3}`))
		got, err := utils.DecodeBody[decodeBodyPayload](req)
		require.NoError(t, err)
		assert.Equal(t, decodeBodyPayload{Name: "a", Count: 3}, got)
	})

	t.Run("unknown fields are ignored", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a","count":3,"extra":true}`))
		got, err := utils.DecodeBody[decodeBodyPayload](req)
		require.NoError(t, err)
		assert.Equal(t, decodeBodyPayload{Name: "a", Count: 3}, got)
	})

	t.Run("null leaves zero value", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`null`))
		got, err := utils.DecodeBody[decodeBodyPayload](req)
		require.NoError(t, err)
		assert.Equal(t, decodeBodyPayload{}, got)
	})

	t.Run("empty body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
		_, err := utils.DecodeBody[decodeBodyPayload](req)
		require.ErrorIs(t, err, io.EOF)
	})

	t.Run("malformed json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":`))
		_, err := utils.DecodeBody[decodeBodyPayload](req)
		require.Error(t, err)
	})

	t.Run("wrong field type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count":"3"}`))
		got, err := utils.DecodeBody[decodeBodyPayload](req)
		require.Error(t, err)
		assert.Equal(t, decodeBodyPayload{}, got)
	})

	t.Run("body read error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Body = errReadCloser{}
		_, err := utils.DecodeBody[decodeBodyPayload](req)
		require.ErrorContains(t, err, "read failed")
	})
}

func FuzzDecodeBody(f *testing.F) {
	for _, seed := range [][]byte{
		[]byte(`{"name":"a","count":3}`),
		[]byte(`null`),
		[]byte(`{}`),
		[]byte(``),
		[]byte(`{"count":`),
		[]byte(`{"count":"x"}`),
		[]byte(`[1,2,3]`),
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
		got, err := utils.DecodeBody[decodeBodyPayload](req)

		req2 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
		got2, err2 := utils.DecodeBody[decodeBodyPayload](req2)
		require.Equal(t, err == nil, err2 == nil)
		require.Equal(t, got, got2)
	})
}
