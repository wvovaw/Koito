import type { SearchResponse } from "~/shared/api/client";

import type { MediaType } from "./query";

export type MergeSearchCleanerFunc = (results: SearchResponse, removedId: number) => SearchResponse;

export interface MediaImageDropTarget {
  itemType: "artist" | "album";
  id: number;
}

export function getMediaImageDropTarget(type: MediaType, imgItemId: number): MediaImageDropTarget {
  return { itemType: type === "Artist" ? "artist" : "album", id: imgItemId };
}

export function getMusicBrainzUrl(type: MediaType, musicbrainzId: string): string {
  return `https://musicbrainz.org/${type.toLowerCase()}/${musicbrainzId}`;
}

export function cleanAlbumMergeResults(results: SearchResponse, removedId: number): SearchResponse {
  return {
    ...results,
    artists: [],
    tracks: [],
    albums: (results.albums ?? []).filter((album) => album.id !== removedId),
  };
}

export function cleanArtistMergeResults(results: SearchResponse, removedId: number): SearchResponse {
  return {
    ...results,
    albums: [],
    tracks: [],
    artists: (results.artists ?? []).filter((artist) => artist.id !== removedId),
  };
}

export function cleanTrackMergeResults(results: SearchResponse, removedId: number): SearchResponse {
  return {
    ...results,
    albums: [],
    artists: [],
    tracks: (results.tracks ?? []).filter((track) => track.id !== removedId),
  };
}
