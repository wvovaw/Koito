import { useMutation, useQueryClient } from "@tanstack/react-query";

import { apiClient, unwrap, type CreatedApiKey } from "~/shared/api/client";
import { clearSessionCache, refreshSession } from "~/shared/providers/session";
import { useToast } from "~/shared/providers/ToastProvider";

import { authKeys } from "./keys";

export interface LoginInput {
  username: string;
  password: string;
  remember: boolean;
}

export interface UpdateUserInput {
  username: string;
  password: string;
}

export function useLogin() {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  return useMutation({
    mutationFn: async (input: LoginInput) =>
      unwrap(
        await apiClient.POST("/apis/web/v1/login", {
          body: {
            username: input.username,
            password: input.password,
            remember_me: input.remember,
          },
        }),
      ),
    onSuccess: async () => {
      await refreshSession(queryClient);
      showToast("Logged in.", { variant: "success" });
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  return useMutation({
    mutationFn: async () => unwrap(await apiClient.POST("/apis/web/v1/logout")),
    onSuccess: () => {
      clearSessionCache(queryClient);
      showToast("Logged out.", { variant: "success" });
    },
  });
}

export function useUpdateUser() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (input: UpdateUserInput) =>
      unwrap(
        await apiClient.PATCH("/apis/web/v1/user", {
          body: { username: input.username, password: input.password },
        }),
      ),
    onSuccess: () => void queryClient.invalidateQueries(),
  });
}

export function useCreateApiKey() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (label: string): Promise<CreatedApiKey> =>
      unwrap(await apiClient.POST("/apis/web/v1/user/apikeys", { body: { label } })),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: authKeys.apiKeys }),
  });
}

export function useDeleteApiKey() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (id: number) =>
      unwrap(await apiClient.DELETE("/apis/web/v1/user/apikeys/{id}", { params: { path: { id } } })),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: authKeys.apiKeys }),
  });
}
