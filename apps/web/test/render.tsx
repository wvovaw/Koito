import type { ReactElement, ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, type RenderOptions, type RenderResult } from "@testing-library/react";
import { createRoutesStub, Outlet } from "react-router";

import Footer from "~/components/Footer";
import Sidebar from "~/components/sidebar/Sidebar";
import { ThemeProvider } from "~/features/theme";
import Home from "~/routes/Home";
import { AppProviders } from "~/shared/providers/AppProviders";
import { createQueryClient } from "~/shared/providers/queryClient";
import { ToastProvider } from "~/shared/providers/ToastProvider";

export function createTestQueryClient() {
  return createQueryClient({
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
      <QueryClientProvider client={queryClient}>
        <ToastProvider>{children}</ToastProvider>
      </QueryClientProvider>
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
      <ToastProvider>
        <Stub initialEntries={[opts.route ?? "/"]} />
      </ToastProvider>
    </QueryClientProvider>,
  );
  return { queryClient, ...result };
}

function AppShell({ queryClient }: { queryClient: QueryClient }) {
  return (
    <AppProviders queryClient={queryClient}>
      <ThemeProvider>
        <div className="flex-col flex sm:flex-row">
          <Sidebar />
          <div className="flex flex-col items-center mx-auto w-full ml-0 sm:ml-[58px]">
            <Outlet />
            <Footer />
          </div>
        </div>
      </ThemeProvider>
    </AppProviders>
  );
}

export function renderApp(initialEntries: string[] = ["/"]) {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([
    {
      path: "/",
      Component: () => <AppShell queryClient={queryClient} />,
      children: [{ index: true, Component: Home }],
    },
  ]);
  const result = render(<Stub initialEntries={initialEntries} />);
  return { queryClient, ...result };
}
