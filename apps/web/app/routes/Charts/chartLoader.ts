import type { ShouldRevalidateFunctionArgs } from "react-router";

import { apiFetch, type PaginatedResponse } from "api/api";

export function normalizePage(value: string | null): number {
  const page = Number(value);
  return Number.isInteger(page) && page > 0 ? page : 1;
}

export async function loadChartPage<T>(
  request: Request,
  path: string,
  errorMessage: string,
): Promise<{ data: PaginatedResponse<T> }> {
  const url = new URL(request.url);
  url.searchParams.set("page", String(normalizePage(url.searchParams.get("page"))));

  try {
    const data = await apiFetch<PaginatedResponse<T>>(path, Object.fromEntries(url.searchParams));
    return { data };
  } catch {
    throw new Response(errorMessage, { status: 500 });
  }
}

export function shouldRevalidateChartSearch({
  currentUrl,
  nextUrl,
  defaultShouldRevalidate,
}: ShouldRevalidateFunctionArgs): boolean {
  if (currentUrl.pathname === nextUrl.pathname && currentUrl.search !== nextUrl.search) {
    return false;
  }
  return defaultShouldRevalidate;
}
