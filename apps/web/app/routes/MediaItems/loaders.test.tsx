import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { Artist as ArtistData } from "~/shared/api/client";

import { AppProviders } from "~/shared/providers/AppProviders";

import { albumAlpha, artistAlpha, trackAlpha } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import { createTestQueryClient } from "../../../test/render";
import Album from "./Album";
import Artist from "./Artist";
import Track from "./Track";

vi.mock("~/features/media/components/InterestGraph", () => ({
  default: () => null,
}));

function renderMediaRoute(initialEntry: string) {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([
    { path: "/artist/:id", Component: Artist },
    { path: "/album/:id", Component: Album },
    { path: "/track/:id", Component: Track },
  ]);
  const result = render(
    <AppProviders queryClient={queryClient}>
      <Stub initialEntries={[initialEntry]} />
    </AppProviders>,
  );
  return { queryClient, ...result };
}

describe("Artist route", () => {
  it("loads and renders artist details through the absolute API URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/artist/:id", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(artistAlpha);
      }),
    );

    renderMediaRoute("/artist/1");

    expect(await screen.findByRole("heading", { name: /Fixture Artist Alpha/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Artist" })).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Fixture Artist Alpha" })).toBeInTheDocument();
    expect(screen.getByText("42 plays")).toBeInTheDocument();
    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/artist/1"]);
  });

  it("shows an error when the artist request fails", async () => {
    server.use(http.get("*/apis/web/v1/artist/:id", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderMediaRoute("/artist/1");

    expect(await screen.findByText(/Failed to load artist: boom/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 3, name: "Artist" })).not.toBeInTheDocument();
  });
});

describe("Album route", () => {
  it("renders album details and navigates to the artist link", async () => {
    const requests: string[] = [];
    const albumArtist: ArtistData = {
      ...artistAlpha,
      id: 101,
      name: "Fixture Album Artist",
      all_time_rank: 3,
    };
    server.use(
      http.get("*/apis/web/v1/album/:id", ({ request }) => {
        requests.push(new URL(request.url).pathname);
        return HttpResponse.json(albumAlpha);
      }),
      http.get("*/apis/web/v1/artist/:id", ({ request, params }) => {
        requests.push(new URL(request.url).pathname);
        expect(params.id).toBe("101");
        return HttpResponse.json(albumArtist);
      }),
    );

    renderMediaRoute("/album/10");

    expect(await screen.findByRole("heading", { name: /Fixture Album Alpha/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Album" })).toBeInTheDocument();
    expect(screen.getByText("30 plays")).toBeInTheDocument();

    const artistLink = screen.getByRole("link", { name: "Fixture Album Artist" });
    expect(artistLink).toHaveAttribute("href", "/artist/101");

    await userEvent.setup().click(artistLink);

    expect(await screen.findByRole("heading", { name: /Fixture Album Artist/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Artist" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toContain("/apis/web/v1/artist/101"));
    expect(requests.filter((path) => path === "/apis/web/v1/album/10")).toHaveLength(1);
  });

  it("shows an error when the album request fails", async () => {
    server.use(http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "not found" }, { status: 404 })));

    renderMediaRoute("/album/999");

    expect(await screen.findByText(/Failed to load album: not found/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 3, name: "Album" })).not.toBeInTheDocument();
  });
});

describe("Track route", () => {
  it("loads the track, then its album, and navigates to the album link", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/track/:id", ({ request }) => {
        requests.push(new URL(request.url).pathname);
        return HttpResponse.json(trackAlpha);
      }),
      http.get("*/apis/web/v1/album/:id", ({ request }) => {
        requests.push(new URL(request.url).pathname);
        return HttpResponse.json(albumAlpha);
      }),
    );

    renderMediaRoute("/track/20");

    expect(await screen.findByRole("heading", { name: /Fixture Track Alpha/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Track" })).toBeInTheDocument();
    expect(screen.getByText("25 plays")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Fixture Track Artist" })).toHaveAttribute("href", "/artist/201");

    const albumLink = screen.getByRole("link", { name: "Fixture Album Alpha" });
    expect(albumLink).toHaveAttribute("href", "/album/10");
    await waitFor(() => expect(requests).toEqual(["/apis/web/v1/track/20", "/apis/web/v1/album/10"]));

    await userEvent.setup().click(albumLink);

    expect(await screen.findByRole("heading", { level: 3, name: "Album" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Fixture Album Alpha/ })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Fixture Album Artist" })).toHaveAttribute("href", "/artist/101");
  });

  it("navigates from the track artist link to the artist route", async () => {
    const requests: string[] = [];
    const trackArtist: ArtistData = {
      ...artistAlpha,
      id: 201,
      name: "Fixture Track Artist",
      all_time_rank: 4,
    };
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json(trackAlpha)),
      http.get("*/apis/web/v1/album/:id", () => HttpResponse.json(albumAlpha)),
      http.get("*/apis/web/v1/artist/:id", ({ request, params }) => {
        requests.push(new URL(request.url).pathname);
        expect(params.id).toBe("201");
        return HttpResponse.json(trackArtist);
      }),
    );

    renderMediaRoute("/track/20");

    expect(await screen.findByRole("heading", { name: /Fixture Track Alpha/ })).toBeInTheDocument();
    const artistLink = screen.getByRole("link", { name: "Fixture Track Artist" });
    expect(artistLink).toHaveAttribute("href", "/artist/201");

    await userEvent.setup().click(artistLink);

    expect(await screen.findByRole("heading", { name: /Fixture Track Artist/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Artist" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toEqual(["/apis/web/v1/artist/201"]));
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

    renderMediaRoute("/track/999");

    expect(await screen.findByText(/Failed to load track: missing/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 3, name: "Track" })).not.toBeInTheDocument();
    expect(albumRequested).toBe(false);
  });

  it("shows the album error when the album request fails", async () => {
    server.use(
      http.get("*/apis/web/v1/track/:id", () => HttpResponse.json(trackAlpha)),
      http.get("*/apis/web/v1/album/:id", () => HttpResponse.json({ error: "unavailable" }, { status: 503 })),
    );

    renderMediaRoute("/track/20");

    expect(await screen.findByText(/Failed to load album for track: unavailable/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /Fixture Track Alpha/ })).not.toBeInTheDocument();
  });
});
