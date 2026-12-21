import { QueryClient, type QueryClientConfig } from "@tanstack/react-query";

import { ApiError } from "~/shared/api/client";

/** Retries transient failures once; never retries aborts or 4xx (401/403 included). */
export function shouldRetryQuery(failureCount: number, error: unknown): boolean {
  if (error instanceof ApiError && (error.aborted || (error.status >= 400 && error.status < 500))) {
    return false;
  }
  return failureCount < 1;
}

export function createQueryClient(config: QueryClientConfig = {}): QueryClient {
  return new QueryClient({
    ...config,
    defaultOptions: {
      ...config.defaultOptions,
      queries: {
        staleTime: 30_000,
        retry: shouldRetryQuery,
        ...config.defaultOptions?.queries,
      },
    },
  });
}

export const appQueryClient = createQueryClient();
