import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { albumAlpha, artistAlpha, trackAlpha } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import { renderWithRouter } from "../../../test/render";
import Album from "./Album";
import Artist from "./Artist";
import Track from "./Track";

vi.mock("./MediaLayout", () => ({
  default: () => null,
}));

describe("Artist route", () => {
  it("loads the artist through the absolute API URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/artist/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(artistAlpha);
      }),
    );

    renderWithRouter(Artist, { path: "/artist/:id", route: "/artist/1" });

    await waitFor(() => expect(requests).toEqual(["http://localhost:3000/apis/web/v1/artist/1"]));
  });

  it("shows an error when the artist request fails", async () => {
    server.use(http.get("*/apis/web/v1/artist/:id", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithRouter(Artist, { path: "/artist/:id", route: "/artist/1" });

    expect(await screen.findByText(/Failed to load artist: boom/)).toBeInTheDocument();
  });
});

describe("Album route", () => {
  it("loads the album through the absolute API URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/album/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(albumAlpha);
      }),
    );

    renderWithRouter(Album, { path: "/album/:id", route: "/album/10" });

    await waitFor(() => expect(requests).toEqual(["http://localhost:3000/apis/web/v1/album/10"]));
  });

  it("shows an error when the album request fails", async () => {
    server.use(http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "not found" }, { status: 404 })));

    renderWithRouter(Album, { path: "/album/:id", route: "/album/999" });

    expect(await screen.findByText(/Failed to load album: not found/)).toBeInTheDocument();
  });
});

describe("Track route", () => {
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

    renderWithRouter(Track, { path: "/track/:id", route: "/track/20" });

    await waitFor(() =>
      expect(requests).toEqual([
        "http://localhost:3000/apis/web/v1/track/20",
        "http://localhost:3000/apis/web/v1/album/10",
      ]),
    );
  });

  it("shows the track error and skips the album request", async () => {
    let albumRequested = false;
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json({ error: "missing" }, { status: 404 })),
      http.get("*/apis/web/v1/album/:id", () => {
        albumRequested = true;
        return HttpResponse.json(albumAlpha);
      }),
    );

    renderWithRouter(Track, { path: "/track/:id", route: "/track/999" });

    expect(await screen.findByText(/Failed to load track: missing/)).toBeInTheDocument();
    expect(albumRequested).toBe(false);
  });

  it("shows the album error when the album request fails", async () => {
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json(trackAlpha)),
      http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "unavailable" }, { status: 503 })),
    );

    renderWithRouter(Track, { path: "/track/:id", route: "/track/20" });

    expect(await screen.findByText(/Failed to load album for track: unavailable/)).toBeInTheDocument();
  });
});
