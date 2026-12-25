import type {
  Album,
  Artist,
  ArtistResolutionCandidate,
  ArtistResolutionCandidatesResponse,
  Config,
  ImageList,
  ListenActivityResponse,
  NowPlaying,
  PaginatedAlbumsResponse,
  PaginatedArtistsResponse,
  PaginatedListensResponse,
  PaginatedTracksResponse,
  RewindStats,
  SearchResponse,
  Stats,
  Track,
  User,
} from "~/shared/api/client";

export const userFixture: User = {
  id: 1,
  username: "admin",
  role: "admin",
};

export const configFixture: Config = {
  default_theme: "yuu",
};

export const firstActivityFixture = {
  time: "2024-01-01T00:00:00Z",
};

export const githubReleaseFixture = {
  tag_name: "0.0.0",
};

export const zeroImageId = "00000000-0000-0000-0000-000000000000";

export const missingImageFixture: ImageList = {
  xs: `/image/${zeroImageId}/64x64.webp`,
  small: `/image/${zeroImageId}/128x128.webp`,
  medium: `/image/${zeroImageId}/300x300.webp`,
  large: `/image/${zeroImageId}/640x640.webp`,
  xl: `/image/${zeroImageId}/1000x1000.webp`,
};

const image = (name: string): ImageList => ({
  xs: `/image/xs/${name}`,
  small: `/image/small/${name}`,
  medium: `/image/medium/${name}`,
  large: `/image/large/${name}`,
  xl: `/image/xl/${name}`,
});

export const resolutionCandidateFixture: ArtistResolutionCandidate = {
  musicbrainz_id: "c7bee23e-f9bb-4dee-b1e3-5d49f81cde11",
  name: "Motorama",
  disambiguation: "Russian band",
  country: "RU",
  area: "Russia",
  type: "Group",
  gender: null,
  begin_date: "2006",
  end_date: null,
  ended: false,
  score: 100,
  aliases: [],
};

export const resolutionCandidatesFixture: ArtistResolutionCandidatesResponse = {
  candidates: [resolutionCandidateFixture],
  fetched_at: 1760000000,
};

export const emptyResolutionCandidatesFixture: ArtistResolutionCandidatesResponse = {
  candidates: [],
  fetched_at: null,
};

export const artistAlpha: Artist = {
  id: 1,
  name: "Fixture Artist Alpha",
  image: image("artist-1"),
  aliases: [],
  listen_count: 42,
  musicbrainz_id: "",
  time_listened: 12345,
  first_listen: 1704067200,
  is_primary: true,
  all_time_rank: 1,
};

const artistBeta: Artist = {
  id: 2,
  name: "Fixture Artist Beta",
  image: image("artist-2"),
  aliases: [],
  listen_count: 30,
  musicbrainz_id: "",
  time_listened: 9000,
  first_listen: 1704067200,
  is_primary: true,
  all_time_rank: 2,
};

export const albumAlpha: Album = {
  id: 10,
  title: "Fixture Album Alpha",
  image: image("album-10"),
  listen_count: 30,
  is_various_artists: false,
  artists: [{ id: 101, name: "Fixture Album Artist" }],
  musicbrainz_id: "",
  time_listened: 9000,
  first_listen: 1704067200,
  all_time_rank: 1,
};

const albumBeta: Album = {
  id: 11,
  title: "Fixture Album Beta",
  image: image("album-11"),
  listen_count: 20,
  is_various_artists: false,
  artists: [{ id: 102, name: "Fixture Album Artist Two" }],
  musicbrainz_id: "",
  time_listened: 6000,
  first_listen: 1704067200,
  all_time_rank: 2,
};

export const trackAlpha: Track = {
  id: 20,
  title: "Fixture Track Alpha",
  artists: [{ id: 201, name: "Fixture Track Artist" }],
  listen_count: 25,
  image: image("track-20"),
  album_id: 10,
  duration: 180,
  musicbrainz_id: "",
  time_listened: 6000,
  first_listen: 1704067200,
  all_time_rank: 1,
};

const trackBeta: Track = {
  id: 21,
  title: "Fixture Track Beta",
  artists: [{ id: 202, name: "Fixture Track Artist Two" }],
  listen_count: 15,
  image: image("track-21"),
  album_id: 11,
  duration: 200,
  musicbrainz_id: "",
  time_listened: 3600,
  first_listen: 1704067200,
  all_time_rank: 2,
};

export const statsFixture: Stats = {
  listen_count: 1234,
  track_count: 321,
  album_count: 45,
  artist_count: 67,
  minutes_listened: 5678,
  days_active: 89,
  avg_daily_plays: 12.34,
  tracks_per_artist: 4.79,
  albums_per_artist: 0.67,
  longest_streak: 15,
};

export const listenActivityFixture: ListenActivityResponse = {
  activity: [
    { start_time: "2026-12-19T12:00:00.000Z", listens: 5 },
    { start_time: "2026-12-18T12:00:00.000Z", listens: 3 },
  ],
  streak: 17,
};

export const topArtistsFixture: PaginatedArtistsResponse = {
  items: [
    { item: artistAlpha, rank: 1 },
    { item: artistBeta, rank: 2 },
  ],
  total_record_count: 2,
  has_next_page: false,
  current_page: 1,
  items_per_page: 5,
};

export const topAlbumsFixture: PaginatedAlbumsResponse = {
  items: [
    { item: albumAlpha, rank: 1 },
    { item: albumBeta, rank: 2 },
  ],
  total_record_count: 2,
  has_next_page: false,
  current_page: 1,
  items_per_page: 5,
};

export const topTracksFixture: PaginatedTracksResponse = {
  items: [
    { item: trackAlpha, rank: 1 },
    { item: trackBeta, rank: 2 },
  ],
  total_record_count: 2,
  has_next_page: false,
  current_page: 1,
  items_per_page: 10,
};

export const listensFixture: PaginatedListensResponse = {
  items: [
    {
      id: 1001,
      time: "2026-12-19T20:15:00.000Z",
      track: {
        id: 301,
        title: "Fixture Listen One",
        artists: [{ id: 401, name: "Fixture Listen Artist" }],
        image: image("listen-301"),
      },
    },
    {
      id: 1002,
      time: "2026-12-19T19:00:00.000Z",
      track: {
        id: 302,
        title: "Fixture Listen Two",
        artists: [{ id: 402, name: "Fixture Listen Artist Two" }],
        image: image("listen-302"),
      },
    },
  ],
  total_record_count: 2,
  has_next_page: true,
  current_page: 1,
  items_per_page: 28,
};

export const rewindStatsFixture: RewindStats = {
  title: "Your 2026 Rewind",
  top_artists: topArtistsFixture.items,
  top_albums: topAlbumsFixture.items,
  top_tracks: topTracksFixture.items,
  minutes_listened: 1234,
  avg_minutes_listened_per_day: 41.1,
  plays: 321,
  avg_plays_per_day: 10.7,
  unique_tracks: 120,
  unique_albums: 45,
  unique_artists: 30,
  new_tracks: 12,
  new_albums: 4,
  new_artists: 3,
};

export const searchResponseFixture: SearchResponse = {
  artists: [artistAlpha],
  albums: [albumAlpha],
  tracks: [trackAlpha],
};

export const nowPlayingFixture: NowPlaying = {
  currently_playing: true,
  track: {
    id: 999,
    title: "Fixture Now Playing Track",
    artists: [{ id: 998, name: "Fixture Now Playing Artist" }],
    listen_count: 1,
    image: image("now-playing"),
    album_id: 997,
    duration: 240,
    musicbrainz_id: "",
    time_listened: 180,
    first_listen: 1704067200,
    all_time_rank: 1,
  },
};
