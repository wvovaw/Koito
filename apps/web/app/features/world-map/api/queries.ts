import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap, type ArtistCountriesResponse, type PaginatedArtistsResponse } from "~/shared/api/client";

import { parseTimeframeQuery } from "../model/query";
import { worldMapKeys } from "./keys";

export function artistCountriesQueryOptions(timeframeQuery: string) {
  return queryOptions<ArtistCountriesResponse>({
    queryKey: worldMapKeys.countries(timeframeQuery),
    placeholderData: (previousData) => previousData,
    refetchInterval: (query) => (query.state.data?.country_backfill_active ? 15000 : false),
    queryFn: async ({ signal }): Promise<ArtistCountriesResponse> =>
      unwrap(
        await apiClient.GET("/apis/web/v1/artist-countries", {
          params: { query: parseTimeframeQuery(new URLSearchParams(timeframeQuery)) },
          signal,
        }),
      ),
  });
}

export function countryArtistsQueryOptions(country: string | null, timeframeQuery: string, q: string, page: number) {
  return queryOptions<PaginatedArtistsResponse>({
    queryKey: worldMapKeys.countryArtists(country, timeframeQuery, q, page),
    enabled: Boolean(country),
    queryFn: async ({ signal }): Promise<PaginatedArtistsResponse> => {
      const query = {
        ...parseTimeframeQuery(new URLSearchParams(timeframeQuery)),
        ...(q ? { q } : {}),
        page,
        limit: 20,
      };
      return unwrap(
        await apiClient.GET("/apis/web/v1/artist-countries/{country}/artists", {
          params: { path: { country: country! }, query },
          signal,
        }),
      );
    },
  });
}
