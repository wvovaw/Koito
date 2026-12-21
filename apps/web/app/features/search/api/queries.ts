import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap, type SearchResponse } from "~/shared/api/client";

import { searchKeys } from "./keys";

export async function fetchSearch(q: string): Promise<SearchResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/search", { params: { query: { q } } }));
}

export function searchQueryOptions(q: string, scope?: number) {
  return queryOptions<SearchResponse>({
    queryKey: searchKeys.query(q, scope),
    queryFn: () => fetchSearch(q),
    enabled: q.length > 0,
  });
}
