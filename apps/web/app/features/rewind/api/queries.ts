import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap, type RewindStats } from "~/shared/api/client";

import { formatRewindTitle } from "../model/period";
import { rewindKeys } from "./keys";

export async function fetchRewindStats(year: number, month: number | undefined): Promise<RewindStats> {
  const query: { year: number; month?: number } = { year };
  if (month !== undefined) query.month = month;
  const stats = await unwrap(await apiClient.GET("/apis/web/v1/summary", { params: { query } }));
  return { ...stats, title: formatRewindTitle(year, month) };
}

export function rewindSummaryQueryOptions(year: number, month: number | undefined) {
  return queryOptions({
    queryKey: rewindKeys.summary(year, month),
    queryFn: () => fetchRewindStats(year, month),
  });
}
