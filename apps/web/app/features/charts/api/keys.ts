import type { ChartQuery } from "../model/query";
import type { TopKind } from "../model/top";

export const chartKeys = {
  page: (endpoint: string, query: ChartQuery) => [endpoint, query] as const,
  top: (kind: TopKind, query: ChartQuery) => [`top/${kind}s`, query] as const,
};
