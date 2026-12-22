import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap, type PaginatedArtistsResponse } from "~/shared/api/client";

import type { UnresolvedArtistsQuery } from "./keys";

import { unresolvedArtistsKeys } from "./keys";

export function unresolvedArtistsQueryOptions(query: UnresolvedArtistsQuery) {
  return queryOptions<PaginatedArtistsResponse>({
    queryKey: unresolvedArtistsKeys.list(query),
    placeholderData: (previousData) => previousData,
    queryFn: async ({ signal }): Promise<PaginatedArtistsResponse> => {
      const trimmedQuery = query.q.trim();
      return unwrap(
        await apiClient.GET("/apis/web/v1/artists/unresolved", {
          params: {
            query: {
              ...(trimmedQuery ? { q: trimmedQuery } : {}),
              ...(query.reason !== "all" ? { reason: query.reason } : {}),
              page: query.page,
              limit: query.limit,
            },
          },
          signal,
        }),
      );
    },
  });
}
