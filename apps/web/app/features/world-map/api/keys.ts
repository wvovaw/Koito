export const worldMapKeys = {
  all: ["artist-countries"] as const,
  countries: (timeframeQuery: string) => ["artist-countries", timeframeQuery] as const,
  countryArtists: (country: string | null, timeframeQuery: string, q: string, page: number) =>
    ["artist-countries", country, timeframeQuery, q, page] as const,
};
