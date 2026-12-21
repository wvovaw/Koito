import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { AppProvider } from "./AppProvider";
import { createQueryClient } from "./queryClient";
import { ToastProvider } from "./ToastProvider";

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
        <AppProvider>{children}</AppProvider>
      </ToastProvider>
    </QueryClientProvider>
  );
}
