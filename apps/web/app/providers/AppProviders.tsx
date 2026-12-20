import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { AppProvider } from "./AppProvider";
import { createQueryClient } from "./queryClient";
import { ThemeProvider } from "./ThemeProvider";

interface AppProvidersProps {
  children: ReactNode;
  queryClient?: QueryClient;
}

export function AppProviders({ children, queryClient }: AppProvidersProps) {
  const [fallbackClient] = useState(() => createQueryClient());
  const client = queryClient ?? fallbackClient;

  return (
    <AppProvider>
      <ThemeProvider>
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      </ThemeProvider>
    </AppProvider>
  );
}
