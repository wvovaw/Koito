import type { UnresolvedReasonFilter } from "../model/unresolved";

export interface UnresolvedArtistsQuery {
  q: string;
  reason: UnresolvedReasonFilter;
  page: number;
  limit: number;
}

export const unresolvedArtistsKeys = {
  all: ["unresolved-artists"] as const,
  list: (query: UnresolvedArtistsQuery) => ["unresolved-artists", query] as const,
};
