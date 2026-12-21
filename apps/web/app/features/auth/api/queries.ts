import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap, type ApiKey } from "~/shared/api/client";

import { authKeys } from "./keys";

export async function fetchApiKeys(): Promise<ApiKey[]> {
  return unwrap(await apiClient.GET("/apis/web/v1/user/apikeys"));
}

export const apiKeysQueryOptions = queryOptions<ApiKey[]>({
  queryKey: authKeys.apiKeys,
  queryFn: fetchApiKeys,
});
