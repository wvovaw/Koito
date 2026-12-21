import { isPeriod, type Period } from "~/shared/api/client";

export type TimeframeQuery = {
  period?: Period;
  year?: number;
  month?: number;
  week?: number;
};

export const TIMEFRAME_KEYS = ["period", "year", "month", "week"] as const;

export function parseTimeframeQuery(params: URLSearchParams): TimeframeQuery {
  const query: TimeframeQuery = {};
  const period = params.get("period");
  if (isPeriod(period)) query.period = period;
  for (const key of ["year", "month", "week"] as const) {
    const value = params.get(key);
    if (value) query[key] = Number(value);
  }
  return query;
}

export function getTimeframeQueryString(params: URLSearchParams): string {
  const timeframeParams = new URLSearchParams();
  for (const key of TIMEFRAME_KEYS) {
    const value = params.get(key);
    if (value) timeframeParams.set(key, value);
  }
  return timeframeParams.toString();
}

export function getCurrentPage(params: URLSearchParams): number {
  return parseInt(params.get("page") || "1", 10);
}

export function withCountrySearchParams(params: URLSearchParams, country: string): URLSearchParams {
  const next = new URLSearchParams(params);
  next.set("country", country);
  next.delete("q");
  next.delete("page");
  return next;
}

export function withPageSearchParams(params: URLSearchParams, page: number): URLSearchParams {
  const next = new URLSearchParams(params);
  next.set("page", String(page));
  return next;
}

export function withSearchQueryParams(params: URLSearchParams, search: string): URLSearchParams {
  const next = new URLSearchParams(params);
  if (search) {
    next.set("q", search);
  } else {
    next.delete("q");
  }
  next.delete("page");
  return next;
}
