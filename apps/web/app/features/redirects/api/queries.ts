import { queryOptions } from "@tanstack/react-query";

import { apiClient, unwrap } from "~/shared/api/client";

import { redirectKeys } from "./keys";

export const redirectsQueryOptions = queryOptions({
  queryKey: redirectKeys.all,
  queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/redirects")),
});
