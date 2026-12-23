import type { MetaDescriptor } from "react-router";

import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { albumAlpha, artistAlpha, trackAlpha } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import { meta as albumChartMeta } from "./Charts/AlbumChart";
import { meta as artistChartMeta } from "./Charts/ArtistChart";
import { meta as listensMeta } from "./Charts/Listens";
import { meta as trackChartMeta } from "./Charts/TrackChart";
import { meta as homeMeta } from "./Home";
import { clientLoader as albumLoader, meta as albumMeta } from "./MediaItems/Album";
import { clientLoader as artistLoader, meta as artistMeta } from "./MediaItems/Artist";
import { clientLoader as trackLoader, meta as trackMeta } from "./MediaItems/Track";
import { meta as redirectsMeta } from "./RedirectsPage";
import { meta as rewindMeta } from "./RewindPage";
import { meta as themeHelperMeta } from "./ThemeHelper";
import { meta as unresolvedArtistsMeta } from "./UnresolvedArtistsPage";
import { meta as worldMapMeta } from "./WorldMapPage";

function routeError(status: number, statusText: string) {
  return { status, statusText, internal: false, data: null };
}

function callMeta(meta: unknown, overrides: Record<string, unknown> = {}): MetaDescriptor[] {
  const base = {
    data: undefined,
    loaderData: undefined,
    params: {},
    location: {
      pathname: "/",
      search: "",
      hash: "",
      state: null,
      key: "default",
    },
    matches: [],
    error: undefined,
  };
  return (meta as (args: Record<string, unknown>) => MetaDescriptor[])({ ...base, ...overrides });
}

describe("route meta", () => {
  it.each([
    ["Home", homeMeta, "Koito", "Koito"],
    ["Top Albums", albumChartMeta, "Top Albums - Koito", "Top Albums - Koito"],
    ["Top Artists", artistChartMeta, "Top Artists - Koito", "Top Artists - Koito"],
    ["Top Tracks", trackChartMeta, "Top Tracks - Koito", "Top Tracks - Koito"],
    ["Listens", listensMeta, "Last Played - Koito", "Last Played - Koito"],
    ["World Map", worldMapMeta, "World Map - Koito", "World Map - Koito"],
    [
      "Unknown artists",
      unresolvedArtistsMeta,
      "Unknown artists - Koito",
      "Artists whose MusicBrainz ID or country could not be resolved automatically.",
    ],
    ["Theme Helper", themeHelperMeta, "Theme Helper - Koito", "Theme Helper - Koito"],
  ])("defines title, og:title and description for %s", (_name, meta, title, description) => {
    expect(callMeta(meta)).toEqual([
      { title },
      { property: "og:title", content: title },
      { name: "description", content: description },
    ]);
  });

  it("uses the current redirects description", () => {
    expect(callMeta(redirectsMeta)).toEqual([
      { title: "Redirects - Koito" },
      { property: "og:title", content: "Redirects - Koito" },
      {
        name: "description",
        content:
          "Incoming scrobbles that match a source are saved to the target track instead. Disable a rule to pause it without deleting it.",
      },
    ]);
  });

  it("derives the rewind title from URL params", () => {
    const location = { pathname: "/rewind", search: "?year=2026&month=5", hash: "", state: null, key: "s" };
    expect(callMeta(rewindMeta, { location })[0]).toEqual({ title: "Your May 2026 Rewind - Koito" });
  });

  it("derives the rewind title from the default period", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 5, 15, 12));
    try {
      expect(callMeta(rewindMeta)[0]).toEqual({ title: "Your May 2026 Rewind - Koito" });
    } finally {
      vi.useRealTimers();
    }
  });

  it("uses loaded media titles and fallbacks", () => {
    expect(callMeta(artistMeta, { loaderData: artistAlpha })[0]).toEqual({
      title: "Fixture Artist Alpha - Koito",
    });
    expect(callMeta(albumMeta, { loaderData: albumAlpha })[0]).toEqual({
      title: "Fixture Album Alpha - Koito",
    });
    expect(callMeta(trackMeta, { loaderData: trackAlpha })[0]).toEqual({
      title: "Fixture Track Alpha - Koito",
    });
    expect(callMeta(artistMeta)[0]).toEqual({ title: "Artist - Koito" });
    expect(callMeta(albumMeta)[0]).toEqual({ title: "Album - Koito" });
    expect(callMeta(trackMeta)[0]).toEqual({ title: "Track - Koito" });
  });

  it("loads media route data for meta and falls back on failures", async () => {
    server.use(
      http.get("*/apis/web/v1/artist/:id", () => HttpResponse.json(artistAlpha)),
      http.get("*/apis/web/v1/album/:id", () => HttpResponse.json(albumAlpha)),
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json(trackAlpha)),
    );

    const artist = await artistLoader({ params: { id: "1" } } as never);
    const album = await albumLoader({ params: { id: "10" } } as never);
    const track = await trackLoader({ params: { id: "20" } } as never);

    expect(callMeta(artistMeta, { loaderData: artist })[0]).toEqual({ title: "Fixture Artist Alpha - Koito" });
    expect(callMeta(albumMeta, { loaderData: album })[0]).toEqual({ title: "Fixture Album Alpha - Koito" });
    expect(callMeta(trackMeta, { loaderData: track })[0]).toEqual({ title: "Fixture Track Alpha - Koito" });
    expect(await artistLoader({ params: { id: "not-a-number" } } as never)).toBeNull();

    server.use(http.get("*/apis/web/v1/artist/:id", () => HttpResponse.json({ error: "boom" }, { status: 500 })));
    expect(await artistLoader({ params: { id: "2" } } as never)).toBeNull();
  });

  it("uses the error title for route errors", () => {
    expect(callMeta(homeMeta, { error: routeError(404, "Not Found") })).toEqual([{ title: "404 - Koito" }]);
    expect(callMeta(homeMeta, { error: routeError(503, "Unavailable") })).toEqual([{ title: "Error - Koito" }]);
    expect(callMeta(homeMeta, { error: new Error("boom") })).toEqual([{ title: "Oops! - Koito" }]);
  });
});
