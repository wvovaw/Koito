import type { Period } from "~/shared/api/client";

export interface LastListensQuery {
  limit: number;
  period: Period;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
  page: number;
}

export interface ListenActivityQuery {
  step: "day";
  range: number;
  month?: number;
  year?: number;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
}

export const listensKeys = {
  all: ["listens"] as const,
  lastAll: ["last-listens"] as const,
  lastListens: (query: LastListensQuery) => ["last-listens", query] as const,
  nowPlaying: ["now-playing"] as const,
  activity: (query: ListenActivityQuery) => ["listen-activity", query] as const,
};
