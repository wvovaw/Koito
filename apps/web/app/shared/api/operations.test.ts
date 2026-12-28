import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "../../../test/mocks/server";
import { type Alias, type TrackMergeConflictResponse } from "./client";
import {
  createAlias,
  deleteAlias,
  deleteCatalogItem,
  deleteListen,
  getAliases,
  mergeAlbums,
  mergeArtists,
  mergeTracks,
  replaceImage,
  setPrimaryAlias,
  submitListen,
  swapTrackTitleArtist,
  updateMusicBrainzId,
} from "./operations";

describe("replaceImage", () => {
  it.each(["artist", "album"] as const)("uploads multipart form data for %s images", async (type) => {
    let captured: { id?: string; contentType: string | null; body: string } | undefined;
    const response = { success: true, image: "00000000-0000-0000-0000-000000000001" };
    server.use(
      http.patch(`*/apis/web/v1/${type}/:id/image`, async ({ request, params }) => {
        captured = {
          id: String(params.id),
          contentType: request.headers.get("content-type"),
          body: await request.text(),
        };
        return HttpResponse.json(response);
      }),
    );

    const form = new FormData();
    form.append("image_url", "https://example.com/cover.png");

    await expect(replaceImage(type, 7, form)).resolves.toEqual(response);

    expect(captured?.id).toBe("7");
    expect(captured?.contentType).toMatch(/^multipart\/form-data; boundary=/);
    expect(captured?.body).toContain('name="image_url"');
    expect(captured?.body).toContain("https://example.com/cover.png");
  });

  it("rejects unsupported image types without sending a request", async () => {
    await expect(replaceImage("track", 7, new FormData())).rejects.toThrow("Unsupported image type: track");
  });
});

describe("merges", () => {
  it.each([
    ["artist", mergeArtists],
    ["album", mergeAlbums],
  ] as const)("merges %ss into the target id and forwards replaceImage", async (type, merge) => {
    const calls: Array<{ id: string; body: unknown }> = [];
    server.use(
      http.post(`*/apis/web/v1/${type}/:id/merge`, async ({ request, params }) => {
        calls.push({ id: String(params.id), body: await request.json() });
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(merge(3, 9)).resolves.toBeUndefined();
    await expect(merge(4, 9, { replaceImage: true })).resolves.toBeUndefined();

    const transferField = type === "artist" ? { transfer_mbid: false } : {};

    expect(calls).toEqual([
      { id: "9", body: { merge_from_id: 3, replace_image: false, ...transferField } },
      { id: "9", body: { merge_from_id: 4, replace_image: true, ...transferField } },
    ]);
  });

  it("forwards transferMbid for artist merges", async () => {
    const calls: Array<{ id: string; body: unknown }> = [];
    server.use(
      http.post("*/apis/web/v1/artist/:id/merge", async ({ request, params }) => {
        calls.push({ id: String(params.id), body: await request.json() });
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(mergeArtists(5, 9, { transferMbid: true })).resolves.toBeUndefined();

    expect(calls).toEqual([
      {
        id: "9",
        body: { merge_from_id: 5, replace_image: false, transfer_mbid: true },
      },
    ]);
  });

  it("returns track merge conflicts without throwing and forwards createRedirect", async () => {
    const calls: Array<{ id: string; body: unknown }> = [];
    const conflict: TrackMergeConflictResponse = {
      conflicting_listens: 2,
      message: "2 listens remain on the source track",
    };
    server.use(
      http.post("*/apis/web/v1/track/:id/merge", async ({ request, params }) => {
        calls.push({ id: String(params.id), body: await request.json() });
        return calls.length === 1 ? new HttpResponse(null, { status: 204 }) : HttpResponse.json(conflict);
      }),
    );

    await expect(mergeTracks(20, 21)).resolves.toBeUndefined();
    await expect(mergeTracks(22, 21, { createRedirect: true })).resolves.toEqual(conflict);

    expect(calls).toEqual([
      { id: "21", body: { merge_from_id: 20, create_redirect: false } },
      { id: "21", body: { merge_from_id: 22, create_redirect: true } },
    ]);
  });
});

describe("swapTrackTitleArtist", () => {
  it("swaps a track title and primary artist with clear_mbid defaulting to true", async () => {
    const calls: Array<{ path: string; body: unknown }> = [];
    server.use(
      http.post("*/apis/web/v1/track/:id/swap", async ({ request, params }) => {
        calls.push({ path: new URL(request.url).pathname, body: await request.json() });
        expect(params.id).toBe("20");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(swapTrackTitleArtist(20)).resolves.toBeUndefined();
    await expect(swapTrackTitleArtist(20, { clearMbid: false })).resolves.toBeUndefined();

    expect(calls).toEqual([
      { path: "/apis/web/v1/track/20/swap", body: { clear_mbid: true } },
      { path: "/apis/web/v1/track/20/swap", body: { clear_mbid: false } },
    ]);
  });
});

describe("listens", () => {
  it("submits listens with floored unix seconds and the web client name", async () => {
    let captured: { method: string; path: string; body: unknown } | undefined;
    server.use(
      http.post("*/apis/web/v1/listens", async ({ request }) => {
        captured = {
          method: request.method,
          path: new URL(request.url).pathname,
          body: await request.json(),
        };
        return new HttpResponse(null, { status: 201 });
      }),
    );

    await expect(submitListen(20, new Date(1_700_000_000_999))).resolves.toBeUndefined();

    expect(captured).toEqual({
      method: "POST",
      path: "/apis/web/v1/listens",
      body: { track_id: 20, unix: 1700000000, client: "Koito Web UI" },
    });
  });

  it("deletes listens by id", async () => {
    let captured: { method: string; path: string } | undefined;
    server.use(
      http.delete("*/apis/web/v1/listens/:id", ({ request, params }) => {
        captured = { method: request.method, path: new URL(request.url).pathname };
        expect(params.id).toBe("1001");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(deleteListen(1001)).resolves.toBeUndefined();
    expect(captured).toEqual({ method: "DELETE", path: "/apis/web/v1/listens/1001" });
  });
});

describe("catalog operations", () => {
  it.each(["artist", "album", "track"] as const)("deletes %s catalog items", async (type) => {
    const calls: Array<{ method: string; path: string }> = [];
    server.use(
      http.delete(`*/apis/web/v1/${type}/:id`, ({ request, params }) => {
        calls.push({ method: request.method, path: new URL(request.url).pathname });
        expect(params.id).toBe("12");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(deleteCatalogItem(type, 12)).resolves.toBeUndefined();
    expect(calls).toEqual([{ method: "DELETE", path: `/apis/web/v1/${type}/12` }]);
  });

  it.each(["artist", "album", "track"] as const)("updates the MusicBrainz ID for %s items", async (type) => {
    const calls: Array<{ path: string; body: unknown }> = [];
    server.use(
      http.patch(`*/apis/web/v1/${type}/:id`, async ({ request, params }) => {
        calls.push({ path: new URL(request.url).pathname, body: await request.json() });
        expect(params.id).toBe("12");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(updateMusicBrainzId(type, 12, "mbid-1")).resolves.toBeUndefined();
    expect(calls).toEqual([{ path: `/apis/web/v1/${type}/12`, body: { mbid: "mbid-1" } }]);
  });

  it("rejects unsupported catalog, alias and MBID types", async () => {
    await expect(deleteCatalogItem("playlist", 1)).rejects.toThrow("Unsupported item type: playlist");
    await expect(updateMusicBrainzId("playlist", 1, "mbid")).rejects.toThrow("Unsupported item type: playlist");
    await expect(getAliases("playlist", 1)).rejects.toThrow("Unsupported alias type: playlist");
    await expect(createAlias("playlist", 1, "alias")).rejects.toThrow("Unsupported alias type: playlist");
    await expect(deleteAlias("playlist", 1, "alias")).rejects.toThrow("Unsupported alias type: playlist");
    await expect(setPrimaryAlias("playlist", 1, "alias")).rejects.toThrow("Unsupported alias type: playlist");
  });
});

describe("aliases", () => {
  it.each(["artist", "album", "track"] as const)("lists %s aliases", async (type) => {
    const aliases: Alias[] = [{ alias: "alpha", source: "Canonical", is_primary: true }];
    const paths: string[] = [];
    server.use(
      http.get(`*/apis/web/v1/${type}/5/aliases`, ({ request }) => {
        paths.push(new URL(request.url).pathname);
        return HttpResponse.json(aliases);
      }),
    );

    await expect(getAliases(type, 5)).resolves.toEqual(aliases);
    expect(paths).toEqual([`/apis/web/v1/${type}/5/aliases`]);
  });

  it.each(["artist", "album", "track"] as const)("creates %s aliases", async (type) => {
    const calls: Array<{ method: string; path: string; body: unknown }> = [];
    server.use(
      http.post(`*/apis/web/v1/${type}/:id/aliases`, async ({ request, params }) => {
        calls.push({
          method: request.method,
          path: new URL(request.url).pathname,
          body: await request.json(),
        });
        expect(params.id).toBe("5");
        return new HttpResponse(null, { status: 201 });
      }),
    );

    await expect(createAlias(type, 5, "New Alias")).resolves.toBeUndefined();
    expect(calls).toEqual([{ method: "POST", path: `/apis/web/v1/${type}/5/aliases`, body: { alias: "New Alias" } }]);
  });

  it.each(["artist", "album", "track"] as const)("deletes %s aliases via the request body", async (type) => {
    const calls: Array<{ method: string; path: string; body: unknown }> = [];
    server.use(
      http.delete(`*/apis/web/v1/${type}/:id/aliases`, async ({ request, params }) => {
        calls.push({
          method: request.method,
          path: new URL(request.url).pathname,
          body: await request.json(),
        });
        expect(params.id).toBe("5");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(deleteAlias(type, 5, "Old Alias")).resolves.toBeUndefined();
    expect(calls).toEqual([{ method: "DELETE", path: `/apis/web/v1/${type}/5/aliases`, body: { alias: "Old Alias" } }]);
  });

  it.each(["artist", "album", "track"] as const)("sets primary %s aliases", async (type) => {
    const calls: Array<{ method: string; path: string; body: unknown }> = [];
    server.use(
      http.patch(`*/apis/web/v1/${type}/:id/aliases/primary`, async ({ request, params }) => {
        calls.push({
          method: request.method,
          path: new URL(request.url).pathname,
          body: await request.json(),
        });
        expect(params.id).toBe("5");
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(setPrimaryAlias(type, 5, "Primary Alias")).resolves.toBeUndefined();
    expect(calls).toEqual([
      { method: "PATCH", path: `/apis/web/v1/${type}/5/aliases/primary`, body: { alias: "Primary Alias" } },
    ]);
  });
});
