import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import LazyWorldMap from "./LazyWorldMap";

vi.mock("./WorldMap", () => {
  throw new Error("Failed to load world map chunk");
});

describe("LazyWorldMap load failure", () => {
  it("shows an inline error when the map chunk fails to load", async () => {
    render(
      <LazyWorldMap
        counts={{}}
        mapData={null}
        onSelect={vi.fn()}
        countryLink={(code) => `/?country=${code}`}
        onClearSearch={vi.fn()}
      />,
    );

    expect(await screen.findByText("Error: Failed to load world map")).toBeInTheDocument();
    await waitFor(() => {
      expect(document.querySelector(".animate-pulse")).not.toBeInTheDocument();
    });
  });
});
