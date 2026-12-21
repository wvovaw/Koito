import { useMutation, useQueryClient } from "@tanstack/react-query";

import { apiClient, unwrap, type TrackRedirect } from "~/shared/api/client";

import { redirectKeys } from "./keys";

export function useToggleRedirect() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (redirect: TrackRedirect) =>
      unwrap(
        await apiClient.PATCH("/apis/web/v1/redirects/{id}", {
          params: { path: { id: redirect.id } },
          body: { enabled: !redirect.enabled },
        }),
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: redirectKeys.all }),
  });
}

export function useDeleteRedirect() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (redirect: TrackRedirect) =>
      unwrap(await apiClient.DELETE("/apis/web/v1/redirects/{id}", { params: { path: { id: redirect.id } } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: redirectKeys.all }),
  });
}
