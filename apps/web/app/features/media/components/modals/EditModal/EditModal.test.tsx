import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { albumAlpha, artistAlpha, trackAlpha } from "../../../../../../test/mocks/fixtures";
import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import EditModal from "./EditModal";

const aliases = [{ id: 5, alias: "alpha", source: "Manual", is_primary: true }];

describe("EditModal", () => {
  it("shows album editors for an album and closes through the modal", async () => {
    const setOpen = vi.fn();
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => HttpResponse.json(aliases)),
      http.get("*/apis/web/v1/album/5", () => HttpResponse.json({ ...albumAlpha, id: 5 })),
      http.get("*/apis/web/v1/album/5/artists", () => HttpResponse.json([artistAlpha])),
    );

    renderWithProviders(<EditModal open setOpen={setOpen} type="Album" id={5} />);

    expect(await screen.findByRole("heading", { name: "Alias Manager" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Mark as Various Artists" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Artist Manager" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Update MusicBrainz ID" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Swap Title and Artist" })).not.toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    await userEvent.setup().click(screen.getByRole("button", { name: "Close" }));

    expect(setOpen).toHaveBeenCalledWith(false);
  });

  it("hides the various-artists editor for tracks and the artist manager for artists", async () => {
    const setOpen = vi.fn();
    server.use(
      http.get("*/apis/web/v1/track/20/aliases", () => HttpResponse.json([])),
      http.get("*/apis/web/v1/track/20/artists", () => HttpResponse.json([artistAlpha])),
      http.get("*/apis/web/v1/track/20", () => HttpResponse.json(trackAlpha)),
      http.get("*/apis/web/v1/artist/7/aliases", () => HttpResponse.json([])),
    );

    const { unmount } = renderWithProviders(<EditModal open setOpen={setOpen} type="track" id={20} />);
    expect(await screen.findByRole("heading", { name: "Artist Manager" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Swap Title and Artist" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Mark as Various Artists" })).not.toBeInTheDocument();
    unmount();

    renderWithProviders(<EditModal open setOpen={setOpen} type="Artist" id={7} />);
    expect(await screen.findByRole("heading", { name: "Alias Manager" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Artist Manager" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Mark as Various Artists" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Swap Title and Artist" })).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Update MusicBrainz ID" })).toBeInTheDocument();
  });
});
