import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import type { Album } from "~/shared/api/client";

import { reloadPage } from "~/shared/lib/pageReload";

import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import SetVariousArtists from "./SetVariousArtist";

vi.mock("~/shared/lib/pageReload", () => ({
  reloadPage: vi.fn(),
}));

function album(isVariousArtists: boolean): Album {
  return {
    id: 5,
    title: "Fixture Album",
    image: { xs: "", small: "", medium: "", large: "", xl: "" },
    listen_count: 0,
    is_various_artists: isVariousArtists,
    artists: [],
    musicbrainz_id: "",
    time_listened: 0,
    first_listen: 0,
    all_time_rank: 0,
  };
}

describe("SetVariousArtists", () => {
  it("updates the album and invalidates the album query after a successful PATCH", async () => {
    let isVariousArtists = false;
    let getCount = 0;
    let patchBody: unknown;
    let releasePatch: (() => void) | undefined;
    const patchGate = new Promise<void>((resolve) => {
      releasePatch = resolve;
    });

    server.use(
      http.get("*/apis/web/v1/album/5", () => {
        getCount += 1;
        return HttpResponse.json(album(isVariousArtists));
      }),
      http.patch("*/apis/web/v1/album/5", async ({ request }) => {
        patchBody = await request.json();
        await patchGate;
        isVariousArtists = (patchBody as { is_various_artists: boolean }).is_various_artists;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderWithProviders(<SetVariousArtists id={5} />);

    const select = await screen.findByLabelText("Mark as Various Artists");
    expect(select).toHaveValue("false");
    expect(getCount).toBe(1);

    const user = userEvent.setup();
    await user.selectOptions(select, "true");

    await waitFor(() => expect(patchBody).toEqual({ is_various_artists: true }));
    expect(select).toBeDisabled();
    releasePatch?.();

    expect(await screen.findByText("Successfully updated album")).toBeInTheDocument();
    await waitFor(() => expect(getCount).toBe(2));
    expect(select).toHaveValue("true");
    expect(select).toBeEnabled();
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("shows the API error, restores the selection, and does not invalidate on failure", async () => {
    let getCount = 0;

    server.use(
      http.get("*/apis/web/v1/album/5", () => {
        getCount += 1;
        return HttpResponse.json(album(false));
      }),
      http.patch("*/apis/web/v1/album/5", () => HttpResponse.json({ error: "cannot update album" }, { status: 400 })),
    );

    renderWithProviders(<SetVariousArtists id={5} />);

    const select = await screen.findByLabelText("Mark as Various Artists");
    await userEvent.setup().selectOptions(select, "true");

    expect(await screen.findByText("cannot update album")).toBeInTheDocument();
    await waitFor(() => expect(select).toBeEnabled());
    expect(select).toHaveValue("false");
    expect(screen.queryByText("Successfully updated album")).not.toBeInTheDocument();
    expect(getCount).toBe(1);
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("shows loading while the album is fetched and surfaces list errors", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/album/5", async () => {
        await gate;
        return HttpResponse.json({ error: "album unavailable" }, { status: 500 });
      }),
    );

    renderWithProviders(<SetVariousArtists id={5} />);

    expect(screen.getByText("Loading...")).toBeInTheDocument();
    release?.();

    expect(await screen.findByText("Error: album unavailable")).toBeInTheDocument();
  });
});
