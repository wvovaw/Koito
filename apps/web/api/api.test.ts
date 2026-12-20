import { describe, expect, it, vi } from "vitest";

import { configFixture, listensFixture, topAlbumsFixture } from "../test/mocks/fixtures";
import {
  createAlias,
  createApiKey,
  deleteAlias,
  deleteApiKey,
  deleteItem,
  deleteListen,
  deleteTrackRedirect,
  getAliases,
  getApiKeys,
  getCfg,
  getRedirects,
  getRewindStats,
  getTopAlbums,
  imageUrl,
  logout,
  mergeAlbums,
  mergeArtists,
  mergeTracks,
  replaceImage,
  setAlbumVariousArtists,
  setPrimaryAlias,
  setTrackRedirectEnabled,
  submitListen,
  updateApiKeyLabel,
  updateMbzId,
  updateUser,
} from "./api";

function mockFetch(...responses: Response[]) {
  const fetchSpy = vi.spyOn(globalThis, "fetch");
  for (const response of responses) {
    fetchSpy.mockResolvedValueOnce(response);
  }
  return fetchSpy;
}

function jsonResponse(payload: unknown, status = 200) {
  return new Response(JSON.stringify(payload), { status });
}

describe("api.ts GET endpoints", () => {
  const cases: { name: string; invoke: () => Promise<unknown>; url: string; payload: unknown }[] = [
    {
      name: "getCfg",
      invoke: getCfg,
      url: "http://localhost:3000/apis/web/v1/config",
      payload: configFixture,
    },
    {
      name: "getApiKeys",
      invoke: getApiKeys,
      url: "http://localhost:3000/apis/web/v1/user/apikeys",
      payload: [{ id: 1, key: "secret", label: "laptop", created_at: "2026-01-01T00:00:00Z" }],
    },
    {
      name: "getAliases",
      invoke: () => getAliases("artist", 3),
      url: "http://localhost:3000/apis/web/v1/artist/3/aliases",
      payload: [{ id: 1, alias: "Alias", source: "user", is_primary: true }],
    },
    {
      name: "getRedirects",
      invoke: getRedirects,
      url: "http://localhost:3000/apis/web/v1/redirects",
      payload: [{ id: 1, enabled: true }],
    },
  ];

  it.each(cases)("$name fetches the absolute URL and returns parsed JSON", async ({ invoke, url, payload }) => {
    const fetchSpy = mockFetch(jsonResponse(payload));

    await expect(invoke()).resolves.toEqual(payload);
    expect(fetchSpy).toHaveBeenCalledWith(url, undefined);
  });

  it("getTopAlbums serializes query params and omits an undefined artist_id", async () => {
    const fetchSpy = mockFetch(jsonResponse(topAlbumsFixture), jsonResponse(topAlbumsFixture));

    await expect(getTopAlbums({ limit: 5, period: "week", page: 2, artist_id: 1 })).resolves.toEqual(topAlbumsFixture);
    expect(fetchSpy).toHaveBeenNthCalledWith(
      1,
      "http://localhost:3000/apis/web/v1/top/albums?period=week&limit=5&page=2&artist_id=1",
      undefined,
    );

    await getTopAlbums({ limit: 5, period: "all_time", page: 1 });
    expect(fetchSpy).toHaveBeenNthCalledWith(
      2,
      "http://localhost:3000/apis/web/v1/top/albums?period=all_time&limit=5&page=1",
      undefined,
    );
  });

  it("getRewindStats omits undefined timeframe fields", async () => {
    const payload = { title: "Your 2025 Rewind", plays: 10 };
    const fetchSpy = mockFetch(jsonResponse(payload), jsonResponse(payload), jsonResponse(payload));

    await getRewindStats({ year: 2025, week: undefined, month: undefined, from: undefined, to: undefined });
    expect(fetchSpy).toHaveBeenNthCalledWith(1, "http://localhost:3000/apis/web/v1/summary?year=2025", undefined);

    await getRewindStats({ week: 1, year: 2025, to: 1_700_000_000 });
    expect(fetchSpy).toHaveBeenNthCalledWith(
      2,
      "http://localhost:3000/apis/web/v1/summary?week=1&year=2025&to=1700000000",
      undefined,
    );

    await getRewindStats({});
    expect(fetchSpy).toHaveBeenNthCalledWith(3, "http://localhost:3000/apis/web/v1/summary", undefined);
  });

  it("createApiKey posts JSON and returns the created key", async () => {
    const key = { id: 1, key: "secret", label: "laptop", created_at: "2026-01-01T00:00:00Z" };
    const fetchSpy = mockFetch(jsonResponse(key, 201));

    await expect(createApiKey("laptop")).resolves.toEqual(key);
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/user/apikeys", {
      method: "POST",
      body: JSON.stringify({ label: "laptop" }),
      headers: { "Content-Type": "application/json" },
    });
  });
});

describe("api.ts Response-returning mutations", () => {
  const cases: { name: string; invoke: () => Promise<Response>; url: string; init: RequestInit }[] = [
    {
      name: "mergeTracks with defaults",
      invoke: () => mergeTracks(1, 2),
      url: "http://localhost:3000/apis/web/v1/track/2/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 1, create_redirect: false }) },
    },
    {
      name: "mergeTracks with createRedirect",
      invoke: () => mergeTracks(1, 2, { createRedirect: true }),
      url: "http://localhost:3000/apis/web/v1/track/2/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 1, create_redirect: true }) },
    },
    {
      name: "mergeAlbums with defaults",
      invoke: () => mergeAlbums(3, 4),
      url: "http://localhost:3000/apis/web/v1/album/4/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 3, replace_image: false }) },
    },
    {
      name: "mergeAlbums with replaceImage",
      invoke: () => mergeAlbums(3, 4, { replaceImage: true }),
      url: "http://localhost:3000/apis/web/v1/album/4/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 3, replace_image: true }) },
    },
    {
      name: "mergeArtists with defaults",
      invoke: () => mergeArtists(5, 6),
      url: "http://localhost:3000/apis/web/v1/artist/6/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 5, replace_image: false }) },
    },
    {
      name: "mergeArtists with replaceImage",
      invoke: () => mergeArtists(5, 6, { replaceImage: true }),
      url: "http://localhost:3000/apis/web/v1/artist/6/merge",
      init: { method: "POST", body: JSON.stringify({ merge_from_id: 5, replace_image: true }) },
    },
    {
      name: "logout",
      invoke: logout,
      url: "http://localhost:3000/apis/web/v1/logout",
      init: { method: "POST" },
    },
    {
      name: "deleteApiKey",
      invoke: () => deleteApiKey(5),
      url: "http://localhost:3000/apis/web/v1/user/apikeys/5",
      init: { method: "DELETE" },
    },
    {
      name: "updateApiKeyLabel",
      invoke: () => updateApiKeyLabel(5, "desktop"),
      url: "http://localhost:3000/apis/web/v1/user/apikeys/5",
      init: {
        method: "PATCH",
        body: JSON.stringify({ label: "desktop" }),
        headers: { "Content-Type": "application/json" },
      },
    },
    {
      name: "deleteItem",
      invoke: () => deleteItem("track", 9),
      url: "http://localhost:3000/apis/web/v1/track/9",
      init: { method: "DELETE" },
    },
    {
      name: "updateUser",
      invoke: () => updateUser("alice", "secret"),
      url: "http://localhost:3000/apis/web/v1/user",
      init: {
        method: "PATCH",
        body: JSON.stringify({ username: "alice", password: "secret" }),
        headers: { "Content-Type": "application/json" },
      },
    },
    {
      name: "createAlias",
      invoke: () => createAlias("artist", 3, "Alias"),
      url: "http://localhost:3000/apis/web/v1/artist/3/aliases",
      init: { method: "POST", body: JSON.stringify({ alias: "Alias" }) },
    },
    {
      name: "deleteAlias",
      invoke: () => deleteAlias("artist", 3, "Alias"),
      url: "http://localhost:3000/apis/web/v1/artist/3/aliases",
      init: { method: "DELETE", body: JSON.stringify({ alias: "Alias" }) },
    },
    {
      name: "setPrimaryAlias",
      invoke: () => setPrimaryAlias("artist", 3, "Alias"),
      url: "http://localhost:3000/apis/web/v1/artist/3/aliases/primary",
      init: { method: "PATCH", body: JSON.stringify({ alias: "Alias" }) },
    },
    {
      name: "updateMbzId",
      invoke: () => updateMbzId("album", 4, "mbid-1"),
      url: "http://localhost:3000/apis/web/v1/album/4",
      init: { method: "PATCH", body: JSON.stringify({ mbid: "mbid-1" }) },
    },
    {
      name: "setAlbumVariousArtists",
      invoke: () => setAlbumVariousArtists(10, true),
      url: "http://localhost:3000/apis/web/v1/album/10",
      init: {
        method: "PATCH",
        body: JSON.stringify({ is_various_artists: true }),
        headers: { "Content-Type": "application/json" },
      },
    },
    {
      name: "setTrackRedirectEnabled",
      invoke: () => setTrackRedirectEnabled(7, false),
      url: "http://localhost:3000/apis/web/v1/redirects/7",
      init: {
        method: "PATCH",
        body: JSON.stringify({ enabled: false }),
        headers: { "Content-Type": "application/json" },
      },
    },
    {
      name: "deleteTrackRedirect",
      invoke: () => deleteTrackRedirect(7),
      url: "http://localhost:3000/apis/web/v1/redirects/7",
      init: { method: "DELETE" },
    },
    {
      name: "deleteListen",
      invoke: () => deleteListen(listensFixture.items[0]),
      url: "http://localhost:3000/apis/web/v1/listens/1001",
      init: { method: "DELETE" },
    },
  ];

  it.each(cases)("$name sends the expected request and returns the raw Response", async ({ invoke, url, init }) => {
    const response = jsonResponse({ ok: true });
    const fetchSpy = mockFetch(response);

    await expect(invoke()).resolves.toBe(response);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy).toHaveBeenCalledWith(url, init);
  });

  it("replaceImage PATCHes the FormData body unchanged", async () => {
    const form = new FormData();
    form.append("image", new Blob(["image"], { type: "image/png" }), "cover.png");
    const response = new Response(null, { status: 204 });
    const fetchSpy = mockFetch(response);

    await expect(replaceImage("artist", 7, form)).resolves.toBe(response);
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/artist/7/image", {
      method: "PATCH",
      body: form,
    });
    expect(fetchSpy.mock.calls[0]?.[1]?.body).toBe(form);
  });

  it("submitListen sends unix seconds and the web client label", async () => {
    const response = new Response(null, { status: 204 });
    const fetchSpy = mockFetch(response);

    await expect(submitListen("20", new Date(1_767_323_045_999))).resolves.toBe(response);
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/listens", {
      method: "POST",
      body: JSON.stringify({ track_id: 20, unix: 1_767_323_045, client: "Koito Web UI" }),
      headers: { "Content-Type": "application/json" },
    });
  });
});

describe("imageUrl", () => {
  it("builds relative image URLs and falls back to the default image", () => {
    expect(imageUrl("42", "small")).toBe("/image/small/42");
    expect(imageUrl("", "xl")).toBe("/image/xl/default");
  });
});
