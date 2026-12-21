import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { ThemeProvider } from "~/features/theme";
import { AppProvider } from "~/shared/providers/AppProvider";
import { createQueryClient } from "~/shared/providers/queryClient";
import { ToastProvider } from "~/shared/providers/ToastProvider";

interface AppProvidersProps {
  children: ReactNode;
  queryClient?: QueryClient;
}

export function AppProviders({ children, queryClient }: AppProvidersProps) {
  const [fallbackClient] = useState(() => createQueryClient());
  const client = queryClient ?? fallbackClient;

  return (
    <QueryClientProvider client={client}>
      <ToastProvider>
        <AppProvider>
          <ThemeProvider>{children}</ThemeProvider>
        </AppProvider>
      </ToastProvider>
    </QueryClientProvider>
  );
}
