export interface InterestQuery {
  buckets: number;
  type: string;
  id: number;
}

export const mediaKeys = {
  artist: (id: number | undefined) => ["artist", id] as const,
  album: (id: number | undefined) => ["album", id] as const,
  track: (id: number | undefined) => ["track", id] as const,
  artistAlbums: (artistId: number) => ["artist-albums", artistId] as const,
  interest: (query: InterestQuery) => ["interest", query] as const,
};
