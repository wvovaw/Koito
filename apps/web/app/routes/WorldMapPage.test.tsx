import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, useLocation } from "react-router";
import { describe, expect, it } from "vitest";

import { WorldMapPage } from "~/features/world-map";
import { AppProvider } from "~/shared/providers/AppProvider";

import { artistAlpha } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";

const countriesFixture = {
  countries: [
    { country: "US", artist_count: 2 },
    { country: "SU", artist_count: 1 },
  ],
  unknown_artist_count: 1,
  pending_artist_count: 0,
  country_backfill_active: false,
};

const artistsFixture = {
  items: [{ item: artistAlpha, rank: 1 }],
  total_record_count: 1,
  has_next_page: false,
  current_page: 2,
  items_per_page: 20,
};

function WorldMapHost() {
  const location = useLocation();
  return (
    <>
      <WorldMapPage />
      <output data-testid="search">{location.search}</output>
    </>
  );
}

function renderWorldMap(entry = "/world-map") {
  const Stub = createRoutesStub([{ path: "/world-map", Component: WorldMapHost }]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[entry]} />
    </AppProvider>,
  );
}

function locationParams() {
  return new URLSearchParams(screen.getByTestId("search").textContent ?? "");
}

describe("WorldMapPage", () => {
  it("loads countries and country artists through the typed client with preserved query params", async () => {
    const mapRequests: URL[] = [];
    const artistRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", ({ request }) => {
        mapRequests.push(new URL(request.url));
        return HttpResponse.json(countriesFixture);
      }),
      http.get("*/apis/web/v1/artist-countries/:country/artists", ({ request }) => {
        artistRequests.push(new URL(request.url));
        return HttpResponse.json(artistsFixture);
      }),
    );

    renderWorldMap("/world-map?period=week&year=2026&country=US&q=ada&page=2");

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(await screen.findByLabelText("World map")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Unknown — 1 artist" })).toBeInTheDocument();
    await waitFor(() => expect(mapRequests).toHaveLength(1));
    await waitFor(() => expect(artistRequests).toHaveLength(1));

    expect(mapRequests[0].pathname).toBe("/apis/web/v1/artist-countries");
    expect(mapRequests[0].search).toBe("?period=week&year=2026");
    expect(artistRequests[0].pathname).toBe("/apis/web/v1/artist-countries/US/artists");
    expect(artistRequests[0].search).toBe("?period=week&year=2026&q=ada&page=2&limit=20");
  });

  it("selects map countries and unknown, clearing q/page and loading country artists", async () => {
    const mapRequests: URL[] = [];
    const artistRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", ({ request }) => {
        mapRequests.push(new URL(request.url));
        return HttpResponse.json(countriesFixture);
      }),
      http.get("*/apis/web/v1/artist-countries/:country/artists", ({ request }) => {
        artistRequests.push(new URL(request.url));
        return HttpResponse.json(artistsFixture);
      }),
    );

    renderWorldMap("/world-map?period=week&q=old&page=2");

    const usPath = await screen.findByRole("button", { name: "United States of America — 2 artists" });
    await waitFor(() => expect(mapRequests).toHaveLength(1));
    const user = userEvent.setup();
    await user.click(usPath);

    await waitFor(() => expect(artistRequests).toHaveLength(1));
    expect(locationParams().get("country")).toBe("US");
    expect(locationParams().get("period")).toBe("week");
    expect(locationParams().get("q")).toBeNull();
    expect(locationParams().get("page")).toBeNull();
    expect(artistRequests[0].pathname).toBe("/apis/web/v1/artist-countries/US/artists");
    expect(artistRequests[0].search).toBe("?period=week&page=1&limit=20");
    expect(screen.getByRole("heading", { name: "United States — 2 artists" })).toBeInTheDocument();
    expect(screen.getByLabelText("Search artists")).toHaveValue("");
    expect(screen.getByRole("link", { name: "Soviet Union — 1 artist" })).toHaveAttribute(
      "href",
      "/world-map?period=week&country=SU",
    );

    await user.click(screen.getByRole("button", { name: "Unknown — 1 artist" }));
    await waitFor(() => expect(artistRequests).toHaveLength(2));
    expect(locationParams().get("country")).toBe("unknown");
    expect(locationParams().get("period")).toBe("week");
    expect(artistRequests[1].pathname).toBe("/apis/web/v1/artist-countries/unknown/artists");
    expect(artistRequests[1].search).toBe("?period=week&page=1&limit=20");
    expect(screen.getByRole("heading", { name: "Unknown — 1 artist" })).toBeInTheDocument();
  });

  it("debounces artist search into the URL and drops page", async () => {
    const artistRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", () => HttpResponse.json(countriesFixture)),
      http.get("*/apis/web/v1/artist-countries/:country/artists", ({ request }) => {
        artistRequests.push(new URL(request.url));
        return HttpResponse.json(artistsFixture);
      }),
    );

    renderWorldMap("/world-map?period=month&year=2026&month=3&country=US&q=ada&page=2");
    const input = await screen.findByLabelText("Search artists");
    expect(input).toHaveValue("ada");
    await waitFor(() => expect(artistRequests).toHaveLength(1));
    expect(artistRequests[0].search).toBe("?period=month&year=2026&month=3&q=ada&page=2&limit=20");

    fireEvent.change(input, { target: { value: "grace" } });
    await waitFor(() => expect(locationParams().get("q")).toBe("grace"), { timeout: 2000 });
    await waitFor(() => expect(artistRequests).toHaveLength(2), { timeout: 2000 });
    expect(locationParams().get("page")).toBeNull();
    expect(locationParams().get("period")).toBe("month");
    expect(artistRequests[1].search).toBe("?period=month&year=2026&month=3&q=grace&page=1&limit=20");

    fireEvent.change(input, { target: { value: "" } });
    await waitFor(() => expect(locationParams().get("q")).toBeNull(), { timeout: 2000 });
    await waitFor(() => expect(artistRequests).toHaveLength(3), { timeout: 2000 });
    expect(artistRequests[2].search).toBe("?period=month&year=2026&month=3&page=1&limit=20");
  });

  it("updates the timeframe through URL period controls and resets country/search/page", async () => {
    const mapRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", ({ request }) => {
        mapRequests.push(new URL(request.url));
        return HttpResponse.json(countriesFixture);
      }),
      http.get("*/apis/web/v1/artist-countries/:country/artists", () => HttpResponse.json(artistsFixture)),
    );

    renderWorldMap("/world-map?period=month&year=2026&month=3&country=US&q=ada&page=2");
    await screen.findByRole("button", { name: "United States of America — 2 artists" });
    await waitFor(() => expect(mapRequests).toHaveLength(1));
    expect(mapRequests[0].search).toBe("?period=month&year=2026&month=3");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Week" }));

    await waitFor(() => expect(mapRequests).toHaveLength(2));
    expect(mapRequests[1].search).toBe("?period=week");
    expect(locationParams().get("period")).toBe("week");
    expect(locationParams().get("page")).toBe("1");
    expect(locationParams().get("country")).toBeNull();
    expect(locationParams().get("q")).toBeNull();
    expect(locationParams().get("year")).toBeNull();
    expect(locationParams().get("month")).toBeNull();
    expect(screen.queryByLabelText("Search artists")).not.toBeInTheDocument();
  });

  it("paginates country artists through the URL while preserving timeframe and search", async () => {
    const artistRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", () => HttpResponse.json(countriesFixture)),
      http.get("*/apis/web/v1/artist-countries/:country/artists", ({ request }) => {
        const url = new URL(request.url);
        artistRequests.push(url);
        const page = Number(url.searchParams.get("page"));
        return HttpResponse.json({
          ...artistsFixture,
          current_page: page,
          has_next_page: page < 3,
          total_record_count: 3,
        });
      }),
    );

    renderWorldMap("/world-map?country=US&period=year&year=2026&page=2");
    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    await waitFor(() => expect(artistRequests).toHaveLength(1));
    expect(artistRequests[0].search).toBe("?period=year&year=2026&page=2&limit=20");
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeEnabled();
    expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeEnabled();

    const user = userEvent.setup();
    await user.click(screen.getAllByRole("button", { name: "Next" })[0]);
    await waitFor(() => expect(artistRequests).toHaveLength(2));
    expect(artistRequests[1].search).toBe("?period=year&year=2026&page=3&limit=20");
    expect(locationParams().get("page")).toBe("3");
    expect(locationParams().get("country")).toBe("US");
    expect(locationParams().get("period")).toBe("year");
    expect(locationParams().get("year")).toBe("2026");
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeDisabled());

    await user.click(screen.getAllByRole("button", { name: "Prev" })[0]);
    await waitFor(() => expect(artistRequests).toHaveLength(3));
    expect(artistRequests[2].search).toBe("?period=year&year=2026&page=2&limit=20");
    expect(locationParams().get("page")).toBe("2");
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeEnabled());
  });

  it("shows backfill progress while countries are being determined", async () => {
    server.use(
      http.get("*/apis/web/v1/artist-countries", () =>
        HttpResponse.json({ ...countriesFixture, country_backfill_active: true, pending_artist_count: 5 }),
      ),
    );

    renderWorldMap();

    expect(await screen.findByText("Determining countries from MusicBrainz… 5 artists left")).toBeInTheDocument();
    expect(screen.queryByText("No artists in this period")).not.toBeInTheDocument();
  });

  it("shows the empty state when the period has no artists", async () => {
    server.use(
      http.get("*/apis/web/v1/artist-countries", () =>
        HttpResponse.json({
          countries: [],
          unknown_artist_count: 0,
          pending_artist_count: 0,
          country_backfill_active: false,
        }),
      ),
    );

    renderWorldMap();

    expect(await screen.findByText("No artists in this period")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Unknown — 0 artists" })).toBeInTheDocument();
    expect(screen.queryByText(/Error:/)).not.toBeInTheDocument();
  });

  it("shows map and country artist errors", async () => {
    server.use(
      http.get("*/apis/web/v1/artist-countries", () => HttpResponse.json({ error: "map failed" }, { status: 500 })),
      http.get("*/apis/web/v1/artist-countries/:country/artists", () =>
        HttpResponse.json({ error: "artists failed" }, { status: 500 }),
      ),
    );

    renderWorldMap("/world-map?country=US");

    expect(await screen.findByText(/Error:\s*map failed/)).toBeInTheDocument();
    expect(await screen.findByText(/Error:\s*artists failed/)).toBeInTheDocument();
    expect(screen.queryByText("No artists in this period")).not.toBeInTheDocument();
  });

  it("shows loading states while the map and country artists are pending", async () => {
    let releaseMap!: () => void;
    let releaseArtists!: () => void;
    let mapRequested = false;
    let artistsRequested = false;
    const mapGate = new Promise<void>((resolve) => {
      releaseMap = resolve;
    });
    const artistsGate = new Promise<void>((resolve) => {
      releaseArtists = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/artist-countries", async () => {
        mapRequested = true;
        await mapGate;
        return HttpResponse.json(countriesFixture);
      }),
      http.get("*/apis/web/v1/artist-countries/:country/artists", async () => {
        artistsRequested = true;
        await artistsGate;
        return HttpResponse.json(artistsFixture);
      }),
    );

    renderWorldMap("/world-map?country=US");
    await waitFor(() => expect(mapRequested).toBe(true));
    expect(screen.getByRole("heading", { name: "United States — 0 artists" })).toBeInTheDocument();
    expect(screen.getByLabelText("Search artists")).toBeInTheDocument();
    expect(screen.queryByText("Fixture Artist Alpha")).not.toBeInTheDocument();

    releaseMap();
    expect(await screen.findByRole("heading", { name: "United States — 2 artists" })).toBeInTheDocument();
    await waitFor(() => expect(artistsRequested).toBe(true));
    expect(screen.queryByText("Fixture Artist Alpha")).not.toBeInTheDocument();

    releaseArtists();
    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
  });
});
