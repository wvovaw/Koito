import { apiFetch, apiRequest } from "./client";

export { apiFetch };

interface getItemsArgs {
  limit: number;
  period: string;
  page: number;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
}
interface getActivityArgs {
  step: string;
  range: number;
  month: number;
  year: number;
  artist_id: number;
  album_id: number;
  track_id: number;
}
interface timeframe {
  week?: number;
  month?: number;
  year?: number;
  from?: number;
  to?: number;
  period?: string;
}
interface getInterestArgs {
  buckets: number;
  artist_id: number;
  album_id: number;
  track_id: number;
}

async function getTopAlbums(args: getItemsArgs): Promise<PaginatedResponse<Ranked<Album>>> {
  return apiFetch<PaginatedResponse<Ranked<Album>>>("/apis/web/v1/top/albums", {
    period: args.period,
    limit: args.limit,
    page: args.page,
    artist_id: args.artist_id,
  });
}

function search(q: string): Promise<SearchResponse> {
  return apiFetch<SearchResponse>("/apis/web/v1/search", { q });
}

function imageUrl(id: string, size: string) {
  if (!id) {
    id = "default";
  }
  return `/image/${size}/${id}`;
}
function replaceImage(type: string, id: string | number, form: FormData): Promise<Response> {
  return apiRequest(`/apis/web/v1/${type}/${id}/image`, {
    method: "PATCH",
    body: form,
  });
}

function mergeTracks(from: number, to: number, options?: MergeOptions): Promise<Response> {
  return apiRequest(`/apis/web/v1/track/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({
      merge_from_id: from,
      create_redirect: options?.createRedirect ?? false,
    }),
  });
}
function mergeAlbums(from: number, to: number, options?: MergeOptions): Promise<Response> {
  return apiRequest(`/apis/web/v1/album/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({
      merge_from_id: from,
      replace_image: options?.replaceImage ?? false,
    }),
  });
}
function mergeArtists(from: number, to: number, options?: MergeOptions): Promise<Response> {
  return apiRequest(`/apis/web/v1/artist/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({
      merge_from_id: from,
      replace_image: options?.replaceImage ?? false,
    }),
  });
}
function login(username: string, password: string, remember: boolean): Promise<Response> {
  return apiRequest(`/apis/web/v1/login`, {
    method: "POST",
    body: JSON.stringify({
      username: username,
      password: password,
      remember_me: remember,
    }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}
function logout(): Promise<Response> {
  return apiRequest(`/apis/web/v1/logout`, {
    method: "POST",
  });
}

function getCfg(): Promise<Config> {
  return apiFetch<Config>(`/apis/web/v1/config`);
}

function submitListen(id: string, ts: Date): Promise<Response> {
  const ms = new Date(ts).getTime();
  const unix = Math.floor(ms / 1000);
  return apiRequest(`/apis/web/v1/listens`, {
    method: "POST",
    body: JSON.stringify({
      track_id: Number(id),
      unix: unix,
      client: "Koito Web UI",
    }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}

function getApiKeys(): Promise<ApiKey[]> {
  return apiFetch<ApiKey[]>(`/apis/web/v1/user/apikeys`);
}
const createApiKey = (label: string): Promise<CreatedApiKey> => {
  return apiFetch<CreatedApiKey>(`/apis/web/v1/user/apikeys`, undefined, {
    method: "POST",
    body: JSON.stringify({ label: label }),
    headers: {
      "Content-Type": "application/json",
    },
  });
};
function deleteApiKey(id: number): Promise<Response> {
  return apiRequest(`/apis/web/v1/user/apikeys/${id}`, {
    method: "DELETE",
  });
}
function updateApiKeyLabel(id: number, label: string): Promise<Response> {
  return apiRequest(`/apis/web/v1/user/apikeys/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ label: label }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}

function deleteItem(itemType: string, id: number): Promise<Response> {
  return apiRequest(`/apis/web/v1/${itemType}/${id}`, {
    method: "DELETE",
  });
}
function updateUser(username: string, password: string) {
  const form = new URLSearchParams();
  form.append("username", username);
  form.append("password", password);
  return apiRequest(`/apis/web/v1/user`, {
    method: "PATCH",
    body: JSON.stringify({ username: username, password: password }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}
function getAliases(type: string, id: number): Promise<Alias[]> {
  return apiFetch<Alias[]>(`/apis/web/v1/${type}/${id}/aliases`);
}
function createAlias(type: string, id: number, alias: string): Promise<Response> {
  return apiRequest(`/apis/web/v1/${type}/${id}/aliases`, {
    method: "POST",
    body: JSON.stringify({ alias: alias }),
  });
}
function deleteAlias(type: string, id: number, alias: string): Promise<Response> {
  return apiRequest(`/apis/web/v1/${type}/${id}/aliases`, {
    method: "DELETE",
    body: JSON.stringify({ alias: alias }),
  });
}
function setPrimaryAlias(type: string, id: number, alias: string): Promise<Response> {
  return apiRequest(`/apis/web/v1/${type}/${id}/aliases/primary`, {
    method: "PATCH",
    body: JSON.stringify({ alias: alias }),
  });
}
function updateMbzId(type: string, id: number, mbzid: string): Promise<Response> {
  return apiRequest(`/apis/web/v1/${type}/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ mbid: mbzid }),
  });
}
function getAlbum(id: number): Promise<Album> {
  return apiFetch<Album>(`/apis/web/v1/album/${id}`);
}
function setAlbumVariousArtists(id: number, isVariousArtists: boolean): Promise<Response> {
  return apiRequest(`/apis/web/v1/album/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ is_various_artists: isVariousArtists }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}

function getRedirects(): Promise<TrackRedirect[]> {
  return apiFetch<TrackRedirect[]>(`/apis/web/v1/redirects`);
}

function setTrackRedirectEnabled(id: number, enabled: boolean): Promise<Response> {
  return apiRequest(`/apis/web/v1/redirects/${id}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ enabled }),
  });
}

function deleteTrackRedirect(id: number): Promise<Response> {
  return apiRequest(`/apis/web/v1/redirects/${id}`, {
    method: "DELETE",
  });
}

function deleteListen(listen: Listen): Promise<Response> {
  return apiRequest(`/apis/web/v1/listens/${listen.id}`, {
    method: "DELETE",
  });
}
function getRewindStats(args: timeframe): Promise<RewindStats> {
  return apiFetch<RewindStats>("/apis/web/v1/summary", {
    week: args.week,
    month: args.month,
    year: args.year,
    from: args.from,
    to: args.to,
  });
}

export {
  getTopAlbums,
  search,
  replaceImage,
  mergeTracks,
  mergeAlbums,
  mergeArtists,
  imageUrl,
  login,
  logout,
  getCfg,
  deleteItem,
  updateUser,
  getAliases,
  createAlias,
  deleteAlias,
  setPrimaryAlias,
  updateMbzId,
  getApiKeys,
  createApiKey,
  deleteApiKey,
  updateApiKeyLabel,
  deleteListen,
  getRedirects,
  setTrackRedirectEnabled,
  deleteTrackRedirect,
  getAlbum,
  setAlbumVariousArtists,
  submitListen,
  getRewindStats,
};
type ImageList = {
  xs: string;
  small: string;
  medium: string;
  large: string;
  xl: string;
};
type Track = {
  id: number;
  title: string;
  artists: SimpleArtists[];
  listen_count: number;
  image: ImageList;
  album_id: number;
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  all_time_rank: number;
};
type SimpleTrack = {
  id: number;
  title: string;
  artists: SimpleArtists[];
  image: ImageList;
};
type Artist = {
  id: number;
  name: string;
  image: ImageList;
  aliases: string[];
  listen_count: number;
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  is_primary: boolean;
  all_time_rank: number;
};
type Album = {
  id: number;
  title: string;
  image: ImageList;
  listen_count: number;
  is_various_artists: boolean;
  artists: SimpleArtists[];
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  all_time_rank: number;
};
type Alias = {
  id: number;
  alias: string;
  source: string;
  is_primary: boolean;
};
type Listen = {
  id: number;
  time: string;
  track: SimpleTrack;
};
type MergeOptions = {
  replaceImage?: boolean;
  createRedirect?: boolean;
};
type TrackRedirect = {
  id: number;
  source_artist: string;
  source_title: string;
  source_album?: string;
  target_track_id: number;
  target_title: string;
  target_artist: string;
  target_image: ImageList;
  origin: string;
  enabled: boolean;
  created_at: string;
};
type PaginatedResponse<T> = {
  items: T[];
  total_record_count: number;
  has_next_page: boolean;
  current_page: number;
  items_per_page: number;
};
type Ranked<T> = {
  item: T;
  rank: number;
};
type ListenActivityItem = {
  start_time: Date;
  listens: number;
};
type ListenActivityResponse = {
  activity: ListenActivityItem[];
  streak: number;
};
type InterestBucket = {
  bucket_start: Date;
  bucket_end: Date;
  listen_count: number;
};
type SimpleArtists = {
  name: string;
  id: number;
};
type Stats = {
  listen_count: number;
  track_count: number;
  album_count: number;
  artist_count: number;
  minutes_listened: number;
  days_active: number;
  avg_daily_plays: number;
  tracks_per_artist: number;
  albums_per_artist: number;
  longest_streak: number;
};
type SearchResponse = {
  albums: Album[];
  artists: Artist[];
  tracks: Track[];
};
type User = {
  id: number;
  username: string;
  role: "user" | "admin";
};
type ApiKey = {
  id: number;
  label: string;
  created_at: string;
};
type CreatedApiKey = ApiKey & {
  key: string;
};
type ApiError = {
  error: string;
};
type Config = {
  default_theme: string;
};
type NowPlaying = {
  currently_playing: boolean;
  track: Track;
};
type RewindStats = {
  title: string;
  top_artists: Ranked<Artist>[];
  top_albums: Ranked<Album>[];
  top_tracks: Ranked<Track>[];
  minutes_listened: number;
  avg_minutes_listened_per_day: number;
  plays: number;
  avg_plays_per_day: number;
  unique_tracks: number;
  unique_albums: number;
  unique_artists: number;
  new_tracks: number;
  new_albums: number;
  new_artists: number;
};

export type {
  getItemsArgs,
  getActivityArgs,
  getInterestArgs,
  Track,
  Artist,
  Album,
  Listen,
  SearchResponse,
  PaginatedResponse,
  Ranked,
  ListenActivityItem,
  ListenActivityResponse,
  InterestBucket,
  User,
  Alias,
  TrackRedirect,
  MergeOptions,
  ApiKey,
  CreatedApiKey,
  ApiError,
  Config,
  NowPlaying,
  Stats,
  RewindStats,
  ImageList,
};
