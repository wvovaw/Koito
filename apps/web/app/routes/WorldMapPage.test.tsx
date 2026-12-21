import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { artistAlpha } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";
import WorldMapPage from "./WorldMapPage";

const countriesFixture = {
  countries: [{ country: "US", artist_count: 2 }],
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

    const Stub = createRoutesStub([{ path: "/world-map", Component: WorldMapPage }]);
    renderWithProviders(
      <AppProvider>
        <Stub initialEntries={["/world-map?period=week&year=2026&country=US&q=ada&page=2"]} />
      </AppProvider>,
    );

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
});
