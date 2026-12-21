export const rewindKeys = {
  all: ["summary"] as const,
  summary: (year: number, month?: number) => ["summary", year, month] as const,
};
