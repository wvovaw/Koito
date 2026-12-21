import { QueryClient, type QueryClientConfig } from "@tanstack/react-query";

export function createQueryClient(config: QueryClientConfig = {}): QueryClient {
  return new QueryClient({
    ...config,
    defaultOptions: {
      ...config.defaultOptions,
      queries: {
        staleTime: 30_000,
        retry: 1,
        ...config.defaultOptions?.queries,
      },
    },
  });
}

export const appQueryClient = createQueryClient();
