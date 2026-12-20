import type { ReactElement, ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, type RenderOptions, type RenderResult } from "@testing-library/react";
import { createRoutesStub } from "react-router";

export function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, staleTime: Infinity } },
  });
}

export function renderWithProviders(
  ui: ReactElement,
  options: Omit<RenderOptions, "wrapper"> = {},
): RenderResult & { queryClient: QueryClient } {
  const queryClient = createTestQueryClient();
  const result = render(ui, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    ),
    ...options,
  });
  return { queryClient, ...result };
}

export function renderWithRouter(
  Component: React.ComponentType,
  opts: { route?: string; path?: string; loader?: () => unknown } = {},
) {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: opts.path ?? "/", Component, loader: opts.loader }]);
  const result = render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={[opts.route ?? "/"]} />
    </QueryClientProvider>,
  );
  return { queryClient, ...result };
}
