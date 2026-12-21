export type TopKind = "album" | "artist" | "track";
export type TopCardKind = Exclude<TopKind, "track">;

export const topConfig = {
  album: { title: "Top albums", chartPath: "/chart/top/albums" },
  artist: { title: "Top artists", chartPath: "/chart/top/artists" },
  track: { title: "Top tracks", chartPath: "/chart/top/tracks" },
} as const satisfies Record<TopKind, { title: string; chartPath: string }>;
