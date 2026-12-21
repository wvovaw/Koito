import { queryOptions } from "@tanstack/react-query";

import type { ChartQuery } from "~/features/charts";

import {
  apiClient,
  unwrap,
  type ListenActivityResponse,
  type NowPlaying,
  type PaginatedListensResponse,
} from "~/shared/api/client";

import { listensKeys, type LastListensQuery, type ListenActivityQuery } from "./keys";

export async function fetchListens(query: ChartQuery): Promise<PaginatedListensResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/listens", { params: { query } }));
}

export function lastListensQueryOptions(query: LastListensQuery) {
  return queryOptions<PaginatedListensResponse>({
    queryKey: listensKeys.lastListens(query),
    queryFn: () => fetchListens(query),
  });
}

export function nowPlayingQueryOptions() {
  return queryOptions<NowPlaying>({
    queryKey: listensKeys.nowPlaying,
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/now-playing")),
  });
}

export function listenActivityQueryOptions(query: ListenActivityQuery) {
  return queryOptions<ListenActivityResponse>({
    queryKey: listensKeys.activity(query),
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/listen-activity", { params: { query } })),
  });
}
