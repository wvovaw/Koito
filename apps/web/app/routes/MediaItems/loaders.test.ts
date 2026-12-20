import type { LoaderFunctionArgs } from "react-router";

import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { albumAlpha, artistAlpha, trackAlpha } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import { clientLoader as albumLoader } from "./Album";
import { clientLoader as artistLoader } from "./Artist";
import { clientLoader as trackLoader } from "./Track";

function loaderArgs(path: string, id: string): LoaderFunctionArgs {
  const url = new URL(`http://localhost:3000${path}`);
  return {
    request: new Request(url),
    url,
    pattern: path,
    params: { id },
    context: {} as never,
  };
}

async function expectResponseError(promise: Promise<unknown>, status: number, message: string) {
  const error = await promise.catch((e: unknown) => e);
  expect(error).toBeInstanceOf(Response);
  expect(error).toMatchObject({ status });
  await expect((error as Response).text()).resolves.toBe(message);
}

describe("Artist clientLoader", () => {
  it("loads the artist through the absolute API URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/artist/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(artistAlpha);
      }),
    );

    await expect(artistLoader(loaderArgs("/artist/1", "1"))).resolves.toEqual(artistAlpha);
    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/artist/1"]);
  });

  it("throws a 500 Response when the artist request fails", async () => {
    server.use(http.get("*/apis/web/v1/artist/:id", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    await expectResponseError(artistLoader(loaderArgs("/artist/1", "1")), 500, "Failed to load artist");
  });
});

describe("Album clientLoader", () => {
  it("loads the album through the absolute API URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/album/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(albumAlpha);
      }),
    );

    await expect(albumLoader(loaderArgs("/album/10", "10"))).resolves.toEqual(albumAlpha);
    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/album/10"]);
  });

  it("throws a 500 Response when the album request fails", async () => {
    server.use(http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "not found" }, { status: 404 })));

    await expectResponseError(albumLoader(loaderArgs("/album/999", "999")), 500, "Failed to load album");
  });
});

describe("Track clientLoader", () => {
  it("loads the track and then its album using track.album_id", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/track/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(trackAlpha);
      }),
      http.get("*/apis/web/v1/album/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(albumAlpha);
      }),
    );

    await expect(trackLoader(loaderArgs("/track/20", "20"))).resolves.toEqual({
      track: trackAlpha,
      album: albumAlpha,
    });
    expect(requests).toEqual([
      "http://localhost:3000/apis/web/v1/track/20",
      "http://localhost:3000/apis/web/v1/album/10",
    ]);
  });

  it("throws a Response with the track request status and skips the album request", async () => {
    let albumRequested = false;
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json({ error: "missing" }, { status: 404 })),
      http.get("*/apis/web/v1/album/:id", () => {
        albumRequested = true;
        return HttpResponse.json(albumAlpha);
      }),
    );

    await expectResponseError(trackLoader(loaderArgs("/track/999", "999")), 404, "Failed to load track");
    expect(albumRequested).toBe(false);
  });

  it("falls back to 500 when the track request rejects without an HTTP response", async () => {
    server.use(http.get("*/apis/web/v1/track/:id", () => HttpResponse.error()));

    await expectResponseError(trackLoader(loaderArgs("/track/20", "20")), 500, "Failed to load track");
  });

  it("throws a Response with the album request status when the album request fails", async () => {
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json(trackAlpha)),
      http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "unavailable" }, { status: 503 })),
    );

    await expectResponseError(trackLoader(loaderArgs("/track/20", "20")), 503, "Failed to load album for track");
  });
});
