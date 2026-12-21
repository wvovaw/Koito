import { queryOptions } from "@tanstack/react-query";

import {
  apiClient,
  unwrap,
  type PaginatedAlbumsResponse,
  type PaginatedArtistsResponse,
  type PaginatedTracksResponse,
} from "~/shared/api/client";

import type { ChartQuery } from "../model/query";
import type { PaginatedData } from "../model/selectors";
import type { TopCardKind } from "../model/top";

import { chartKeys } from "./keys";

export async function fetchTopAlbums(query: ChartQuery): Promise<PaginatedAlbumsResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/top/albums", { params: { query } }));
}

export async function fetchTopArtists(query: ChartQuery): Promise<PaginatedArtistsResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/top/artists", { params: { query } }));
}

export async function fetchTopTracks(query: ChartQuery): Promise<PaginatedTracksResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/top/tracks", { params: { query } }));
}

export function topCardQueryOptions(kind: TopCardKind, query: ChartQuery) {
  return queryOptions<PaginatedAlbumsResponse | PaginatedArtistsResponse>({
    queryKey: chartKeys.top(kind, query),
    queryFn: () => (kind === "album" ? fetchTopAlbums(query) : fetchTopArtists(query)),
  });
}

export function topTracksQueryOptions(query: ChartQuery) {
  return queryOptions<PaginatedTracksResponse>({
    queryKey: chartKeys.top("track", query),
    queryFn: () => fetchTopTracks(query),
  });
}

export function chartPageQueryOptions<T>(
  endpoint: string,
  query: ChartQuery,
  fetchPage: (query: ChartQuery) => Promise<PaginatedData<T>>,
) {
  return queryOptions<PaginatedData<T>>({
    queryKey: chartKeys.page(endpoint, query),
    queryFn: () => fetchPage(query),
  });
}
