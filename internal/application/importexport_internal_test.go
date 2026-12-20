package application

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type internalImportSubmitter struct {
	calls int
}

func (s *internalImportSubmitter) SubmitListen(context.Context, SubmitListenOpts) error {
	s.calls++
	return nil
}

func TestImportExportImportTimeWindow(t *testing.T) {
	start := time.Unix(1000, 0)
	end := time.Unix(2000, 0)
	tests := []struct {
		name   string
		after  time.Time
		before time.Time
		check  time.Time
		want   bool
	}{
		{name: "no window", check: time.Unix(500, 0), want: true},
		{name: "only lower bound before", after: start, check: time.Unix(999, 0), want: false},
		{name: "only lower bound equal", after: start, check: start, want: true},
		{name: "only lower bound after", after: start, check: time.Unix(1001, 0), want: true},
		{name: "only upper bound after", before: end, check: time.Unix(2001, 0), want: false},
		{name: "only upper bound equal", before: end, check: end, want: true},
		{name: "only upper bound before", before: end, check: time.Unix(1999, 0), want: true},
		{name: "both before", after: start, before: end, check: time.Unix(999, 0), want: false},
		{name: "both lower equal", after: start, before: end, check: start, want: true},
		{name: "both inside", after: start, before: end, check: time.Unix(1500, 0), want: true},
		{name: "both upper equal", after: start, before: end, check: end, want: true},
		{name: "both after", after: start, before: end, check: time.Unix(2001, 0), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &ImportExportService{Config: ImportExportConfig{
				ImportAfter:  tt.after,
				ImportBefore: tt.before,
			}}
			assert.Equal(t, tt.want, svc.inImportTimeWindow(tt.check))
		})
	}
}

func TestImportExportThrottle(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "import"), 0o755))
	content := `[` +
		`{"ts":"2026-12-20T10:00:00Z","master_metadata_track_name":"One","master_metadata_album_artist_name":"Artist","reason_end":"trackdone","ms_played":1000},` +
		`{"ts":"2026-12-20T10:01:00Z","master_metadata_track_name":"Two","master_metadata_album_artist_name":"Artist","reason_end":"trackdone","ms_played":1000}` +
		`]`
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "import", "Streaming_History_Audio_throttle.json"), []byte(content), 0o644))

	submitter := &internalImportSubmitter{}
	svc := NewImportExportService(ImportExportDeps{
		Catalog: submitter,
		Config: ImportExportConfig{
			ConfigDir:        configDir,
			ThrottleImportMs: 25,
		},
	})
	var sleeps []time.Duration
	svc.sleep = func(d time.Duration) {
		sleeps = append(sleeps, d)
	}

	require.NoError(t, svc.ImportSpotifyFile(context.Background(), "Streaming_History_Audio_throttle.json"))
	assert.Equal(t, 2, submitter.calls)
	assert.Equal(t, []time.Duration{25 * time.Millisecond, 25 * time.Millisecond}, sleeps)

	configDir = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "import"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "import", "Streaming_History_Audio_nothrottle.json"), []byte(content), 0o644))
	submitter = &internalImportSubmitter{}
	svc = NewImportExportService(ImportExportDeps{
		Catalog: submitter,
		Config: ImportExportConfig{
			ConfigDir:        configDir,
			ThrottleImportMs: 0,
		},
	})
	svc.sleep = func(time.Duration) {
		t.Fatal("sleep must not be called when throttle is disabled")
	}
	require.NoError(t, svc.ImportSpotifyFile(context.Background(), "Streaming_History_Audio_nothrottle.json"))
	assert.Equal(t, 2, submitter.calls)
}
