import type { ChartQuery } from "../model/query";

export const chartKeys = {
  page: (endpoint: string, query: ChartQuery) => [endpoint, query] as const,
};
