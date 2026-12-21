import { queryOptions } from "@tanstack/react-query";

import {
  apiClient,
  unwrap,
  type Album,
  type Artist,
  type InterestBucket,
  type PaginatedAlbumsResponse,
  type Track,
} from "~/shared/api/client";

import { mediaKeys, type InterestQuery } from "./keys";

function requireId(id: number | undefined): number {
  if (id === undefined) throw new Error("Invalid media id");
  return id;
}

export async function fetchArtist(id: number): Promise<Artist> {
  return unwrap(await apiClient.GET("/apis/web/v1/artist/{id}", { params: { path: { id } } }));
}

export function artistQueryOptions(id: number | undefined) {
  return queryOptions<Artist>({
    queryKey: mediaKeys.artist(id),
    enabled: id !== undefined,
    queryFn: () => fetchArtist(requireId(id)),
  });
}

export async function fetchAlbum(id: number): Promise<Album> {
  return unwrap(await apiClient.GET("/apis/web/v1/album/{id}", { params: { path: { id } } }));
}

export function albumQueryOptions(id: number | undefined) {
  return queryOptions<Album>({
    queryKey: mediaKeys.album(id),
    enabled: id !== undefined,
    queryFn: () => fetchAlbum(requireId(id)),
  });
}

export async function fetchTrack(id: number): Promise<Track> {
  return unwrap(await apiClient.GET("/apis/web/v1/track/{id}", { params: { path: { id } } }));
}

export function trackQueryOptions(id: number | undefined) {
  return queryOptions<Track>({
    queryKey: mediaKeys.track(id),
    enabled: id !== undefined,
    queryFn: () => fetchTrack(requireId(id)),
  });
}

export function artistAlbumsQueryOptions(artistId: number) {
  return queryOptions<PaginatedAlbumsResponse>({
    queryKey: mediaKeys.artistAlbums(artistId),
    queryFn: async () =>
      unwrap(
        await apiClient.GET("/apis/web/v1/top/albums", {
          params: { query: { period: "all_time", limit: 99, artist_id: artistId } },
        }),
      ),
  });
}

async function fetchInterest({ buckets, type, id }: InterestQuery): Promise<InterestBucket[]> {
  switch (type.toLowerCase()) {
    case "artist":
      return unwrap(
        await apiClient.GET("/apis/web/v1/artist/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    case "album":
      return unwrap(
        await apiClient.GET("/apis/web/v1/album/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    case "track":
      return unwrap(
        await apiClient.GET("/apis/web/v1/track/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    default:
      throw new Error(`Unsupported interest type: ${type}`);
  }
}

export function interestQueryOptions(args: InterestQuery) {
  return queryOptions<InterestBucket[]>({
    queryKey: mediaKeys.interest(args),
    queryFn: () => fetchInterest(args),
  });
}
