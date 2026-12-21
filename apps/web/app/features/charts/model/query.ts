import { isPeriod, type Period } from "~/shared/api/client";

export interface ChartQuery {
  page: number;
  limit?: number;
  period?: Period;
  year?: number;
  month?: number;
  week?: number;
  from?: number;
  to?: number;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
}

export function normalizePage(value: string | null): number {
  const page = Number(value);
  return Number.isInteger(page) && page > 0 ? page : 1;
}

export function parseChartQuery(params: URLSearchParams): ChartQuery {
  const query: ChartQuery = { page: normalizePage(params.get("page")) };
  const period = params.get("period");
  if (isPeriod(period)) query.period = period;
  const numericKeys = ["limit", "year", "month", "week", "from", "to", "artist_id", "album_id", "track_id"] as const;
  for (const key of numericKeys) {
    const raw = params.get(key);
    if (raw === null) continue;
    const value = Number(raw);
    if (Number.isFinite(value)) query[key] = value;
  }
  return query;
}
