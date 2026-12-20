package application_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
)

func TestSubmitListenUsesInjectedArtistSeparators(t *testing.T) {
	cases := []struct {
		name       string
		artist     string
		separators []*regexp.Regexp
		want       []string
	}{
		{
			name:   "nil separators use default",
			artist: "Alpha · Beta",
			want:   []string{"Alpha", "Beta"},
		},
		{
			name:       "empty separators use default",
			artist:     "Gamma · Delta",
			separators: []*regexp.Regexp{},
			want:       []string{"Gamma", "Delta"},
		},
		{
			name:   "default separators do not split custom delimiter",
			artist: "Epsilon // Zeta",
			want:   []string{"Epsilon // Zeta"},
		},
		{
			name:       "custom separators split artist",
			artist:     "Eta // Theta",
			separators: []*regexp.Regexp{regexp.MustCompile(`\s*//\s*`)},
			want:       []string{"Eta", "Theta"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestDB()
			t.Cleanup(func() { store.Close(context.Background()) })
			ctx := context.Background()

			err := newTestCatalogService(store, &mbz.MbzErrorCaller{}, nil).SubmitListen(ctx, application.SubmitListenOpts{
				Artist:           tt.artist,
				TrackTitle:       "Track",
				ReleaseTitle:     "Album",
				Time:             time.Now(),
				UserID:           1,
				ArtistSeparators: tt.separators,
			})
			require.NoError(t, err)

			count, err := store.Count("SELECT COUNT(*) FROM artists")
			require.NoError(t, err)
			require.Equal(t, len(tt.want), count)
			for _, name := range tt.want {
				_, err := store.GetArtist(ctx, db.GetArtistOpts{Name: name})
				require.NoError(t, err, "expected artist %q", name)
			}
		})
	}
}
