export const searchKeys = {
  all: ["search"] as const,
  query: (q: string, scope?: number) =>
    scope === undefined ? (["search", q] as const) : (["search", q, scope] as const),
};
