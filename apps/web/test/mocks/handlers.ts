import { http, HttpResponse } from "msw";

import {
  configFixture,
  emptyResolutionCandidatesFixture,
  firstActivityFixture,
  githubReleaseFixture,
  listenActivityFixture,
  listensFixture,
  nowPlayingFixture,
  rewindStatsFixture,
  searchResponseFixture,
  statsFixture,
  topAlbumsFixture,
  topArtistsFixture,
  topTracksFixture,
  userFixture,
} from "./fixtures";

export const handlers = [
  http.get("*/apis/web/v1/user", () => HttpResponse.json(userFixture)),
  http.get("*/apis/web/v1/config", () => HttpResponse.json(configFixture)),
  http.get("*/apis/web/v1/first-activity", () => HttpResponse.json(firstActivityFixture)),
  http.get("https://api.github.com/repos/wvovaw/Koito/releases/latest", () => HttpResponse.json(githubReleaseFixture)),
  http.get("*/apis/web/v1/stats", () => HttpResponse.json(statsFixture)),
  http.get("*/apis/web/v1/listen-activity", () => HttpResponse.json(listenActivityFixture)),
  http.get("*/apis/web/v1/top/artists", () => HttpResponse.json(topArtistsFixture)),
  http.get("*/apis/web/v1/top/albums", () => HttpResponse.json(topAlbumsFixture)),
  http.get("*/apis/web/v1/top/tracks", () => HttpResponse.json(topTracksFixture)),
  http.get("*/apis/web/v1/listens", () => HttpResponse.json(listensFixture)),
  http.get("*/apis/web/v1/now-playing", () => HttpResponse.json(nowPlayingFixture)),
  http.get("*/apis/web/v1/summary", () => HttpResponse.json(rewindStatsFixture)),
  http.get("*/apis/web/v1/search", () => HttpResponse.json(searchResponseFixture)),
  http.get("*/apis/web/v1/artist/:id/resolution-candidates", () => HttpResponse.json(emptyResolutionCandidatesFixture)),
];
