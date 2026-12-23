import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { ArtistCountriesResponse } from "~/shared/api/client";

import WorldMap, { type WorldMapProps } from "./WorldMap";

const mapData: ArtistCountriesResponse = {
  countries: [
    { country: "US", artist_count: 2 },
    { country: "SU", artist_count: 1 },
  ],
  unknown_artist_count: 3,
  pending_artist_count: 0,
  country_backfill_active: false,
};

function renderMap(overrides: Partial<WorldMapProps> = {}) {
  const props: WorldMapProps = {
    counts: { US: 2 },
    mapData,
    onSelect: vi.fn(),
    countryLink: (code) => `/world-map?period=week&country=${code}`,
    onClearSearch: vi.fn(),
    ...overrides,
  };
  const Stub = createRoutesStub([
    { path: "/", Component: () => <WorldMap {...props} /> },
    { path: "/world-map", Component: () => null },
  ]);
  const result = render(<Stub initialEntries={["/"]} />);
  return { ...result, props };
}

describe("WorldMap", () => {
  it("selects countries with artists by click and keyboard and ignores countries without artists", async () => {
    const onSelect = vi.fn();
    renderMap({ onSelect });

    const us = screen.getByRole("button", { name: "United States of America — 2 artists" });
    const germany = screen.getByLabelText("Germany — 0 artists");
    expect(germany).not.toHaveAttribute("role");

    fireEvent.click(germany);
    expect(onSelect).not.toHaveBeenCalled();

    const user = userEvent.setup();
    await user.click(us);
    expect(onSelect).toHaveBeenLastCalledWith("US");

    fireEvent.keyDown(us, { key: "Enter" });
    expect(onSelect).toHaveBeenLastCalledWith("US");

    fireEvent.keyDown(us, { key: " " });
    expect(onSelect).toHaveBeenCalledTimes(3);
  });

  it("shows the tooltip on hover and clears it on leave", () => {
    renderMap();

    const us = screen.getByRole("button", { name: "United States of America — 2 artists" });
    fireEvent.mouseMove(us, { clientX: 10, clientY: 20 });
    expect(screen.getByText("United States of America — 2 artists")).toBeInTheDocument();

    fireEvent.mouseLeave(us);
    expect(screen.queryByText("United States of America — 2 artists")).not.toBeInTheDocument();
  });

  it("selects unknown from the button and clears search when following an extra country link", async () => {
    const onSelect = vi.fn();
    const onClearSearch = vi.fn();
    renderMap({ onSelect, onClearSearch, selected: "unknown" });
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "Unknown — 3 artists" }));
    expect(onSelect).toHaveBeenCalledWith("unknown");

    const reviewLink = screen.getByRole("link", { name: "Review unknown artists" });
    expect(reviewLink).toHaveAttribute("href", "/artists/unresolved");

    const extra = screen.getByRole("link", { name: "Soviet Union — 1 artist" });
    expect(extra).toHaveAttribute("href", "/world-map?period=week&country=SU");
    await user.click(extra);
    expect(onClearSearch).toHaveBeenCalledTimes(1);
  });
});
