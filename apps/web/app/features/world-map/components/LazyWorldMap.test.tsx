import { screen } from "@testing-library/react";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { ArtistCountriesResponse } from "~/shared/api/client";

import { renderWithProviders } from "../../../../test/render";
import LazyWorldMap from "./LazyWorldMap";

const mapData: ArtistCountriesResponse = {
  countries: [
    { country: "US", artist_count: 2 },
    { country: "SU", artist_count: 1 },
  ],
  unknown_artist_count: 1,
  pending_artist_count: 0,
  country_backfill_active: false,
};

describe("LazyWorldMap", () => {
  it("shows a skeleton fallback while loading and renders the map module afterwards", async () => {
    const Stub = createRoutesStub([
      {
        path: "/",
        Component: () => (
          <LazyWorldMap
            counts={{ US: 2 }}
            mapData={mapData}
            selected="US"
            onSelect={vi.fn()}
            countryLink={(code) => `/?country=${code}`}
            onClearSearch={vi.fn()}
          />
        ),
      },
    ]);

    const { container } = renderWithProviders(<Stub />);

    expect(container.querySelector(".animate-pulse")).toBeInTheDocument();

    expect(await screen.findByLabelText("World map")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Unknown — 1 artist" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Soviet Union — 1 artist" })).toBeInTheDocument();
    expect(container.querySelector(".animate-pulse")).not.toBeInTheDocument();
  });
});
