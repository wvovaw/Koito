import type { SearchResponse } from "~/shared/api/client";

export type SearchArtist = NonNullable<SearchResponse["artists"]>[number];
export type SearchAlbum = NonNullable<SearchResponse["albums"]>[number];
export type SearchTrack = NonNullable<SearchResponse["tracks"]>[number];
export type SearchItem = SearchArtist | SearchAlbum | SearchTrack;

export type SearchResultKind = "artist" | "album" | "track";

interface SearchResultBase {
  kind: SearchResultKind;
  id: number;
  title: string;
  subtitle?: string;
  image: string;
}

export interface SearchArtistResult extends SearchResultBase {
  kind: "artist";
  item: SearchArtist;
}

export interface SearchAlbumResult extends SearchResultBase {
  kind: "album";
  item: SearchAlbum;
}

export interface SearchTrackResult extends SearchResultBase {
  kind: "track";
  item: SearchTrack;
}

export type SearchResult = SearchArtistResult | SearchAlbumResult | SearchTrackResult;

export interface SearchResultsByKind {
  artists: SearchArtistResult[];
  albums: SearchAlbumResult[];
  tracks: SearchTrackResult[];
}

export function searchResultKey(result: Pick<SearchResult, "kind" | "id">): string {
  return `${result.kind}:${result.id}`;
}

export function searchResultPath(result: Pick<SearchResult, "kind" | "id">): string {
  return `/${result.kind}/${result.id}`;
}

function toArtistResult(artist: SearchArtist): SearchArtistResult {
  return {
    kind: "artist",
    id: artist.id,
    title: artist.name,
    image: artist.image.small,
    item: artist,
  };
}

function toAlbumResult(album: SearchAlbum): SearchAlbumResult {
  return {
    kind: "album",
    id: album.id,
    title: album.title,
    subtitle: album.is_various_artists ? "Various Artists" : (album.artists?.[0]?.name ?? ""),
    image: album.image.small,
    item: album,
  };
}

function toTrackResult(track: SearchTrack): SearchTrackResult {
  return {
    kind: "track",
    id: track.id,
    title: track.title,
    subtitle: (track.artists ?? []).map((artist) => artist.name).join(", "),
    image: track.image.small,
    item: track,
  };
}

export function selectSearchResults(data: SearchResponse | undefined): SearchResultsByKind {
  if (!data) return { artists: [], albums: [], tracks: [] };
  return {
    artists: (data.artists ?? []).map(toArtistResult),
    albums: (data.albums ?? []).map(toAlbumResult),
    tracks: (data.tracks ?? []).map(toTrackResult),
  };
}
