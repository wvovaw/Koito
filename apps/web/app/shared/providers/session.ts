import type { QueryClient } from "@tanstack/react-query";

import type { User } from "~/shared/api/client";

export const sessionUserKey = ["user"] as const;

const preservedQueryKeys = new Set(["config", "user"]);

export function getSessionUser(queryClient: QueryClient): User | null {
  return queryClient.getQueryData<User | null>(sessionUserKey) ?? null;
}

/** Drops the current user and cached data that may belong to the previous session. */
export function clearSessionCache(queryClient: QueryClient): void {
  queryClient.setQueryData<User | null>(sessionUserKey, null);
  queryClient.removeQueries({
    predicate: (query) => !preservedQueryKeys.has(String(query.queryKey[0])),
  });
}

/** Refreshes the session user after logging in and drops data from the guest view. */
export async function refreshSession(queryClient: QueryClient): Promise<void> {
  queryClient.removeQueries({
    predicate: (query) => !preservedQueryKeys.has(String(query.queryKey[0])),
  });
  await queryClient.refetchQueries({ queryKey: sessionUserKey });
}
