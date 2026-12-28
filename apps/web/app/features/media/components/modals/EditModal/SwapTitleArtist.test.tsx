import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import type { Track } from "~/shared/api/client";

import { trackAlpha } from "../../../../../../test/mocks/fixtures";
import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import SwapTitleArtist from "./SwapTitleArtist";

const secondArtist = { id: 202, name: "Second Artist" };

describe("SwapTitleArtist", () => {
  it("shows the swap preview, confirms, calls the endpoint and invalidates queries", async () => {
    let getCount = 0;
    let postBody: unknown;
    let postPath = "";
    server.use(
      http.get("*/apis/web/v1/track/20", () => {
        getCount += 1;
        return HttpResponse.json(trackAlpha);
      }),
      http.post("*/apis/web/v1/track/20/swap", async ({ request }) => {
        postPath = new URL(request.url).pathname;
        postBody = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { queryClient } = renderWithProviders(<SwapTitleArtist id={20} />);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    expect(await screen.findByRole("heading", { name: "Swap Title and Artist" })).toBeInTheDocument();
    expect(await screen.findByText(/Swap the track title and primary artist in place/)).toBeInTheDocument();
    expect(screen.getAllByText("Fixture Track Alpha")).toHaveLength(2);
    expect(postBody).toBeUndefined();

    await user.click(screen.getByRole("button", { name: "Swap title and artist" }));
    expect(screen.getByText(/Confirm:/)).toBeInTheDocument();
    expect(postBody).toBeUndefined();

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/Confirm:/)).not.toBeInTheDocument();
    expect(postBody).toBeUndefined();

    await user.click(screen.getByRole("button", { name: "Swap title and artist" }));
    await user.click(screen.getByRole("button", { name: "Confirm swap" }));

    await waitFor(() => expect(postBody).toEqual({ clear_mbid: true }));
    expect(postPath).toBe("/apis/web/v1/track/20/swap");
    expect(await screen.findByText("Title and artist swapped.")).toBeInTheDocument();
    await waitFor(() => expect(invalidateSpy).toHaveBeenCalledWith());
    await waitFor(() => expect(getCount).toBe(2));
  });

  it("warns about multiple artists and can keep the MusicBrainz ID", async () => {
    let postBody: unknown;
    const multiArtistTrack: Track = {
      ...trackAlpha,
      musicbrainz_id: "11111111-1111-1111-1111-111111111111",
      artists: [trackAlpha.artists[0], secondArtist],
    };
    server.use(
      http.get("*/apis/web/v1/track/20", () => HttpResponse.json(multiArtistTrack)),
      http.post("*/apis/web/v1/track/20/swap", async ({ request }) => {
        postBody = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<SwapTitleArtist id={20} />);

    expect(
      await screen.findByText(/This track has multiple artists\. Only the primary artist will be swapped/),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Swap title and artist" }));

    const checkbox = screen.getByRole("checkbox", { name: /Clear the track MusicBrainz ID/ });
    expect(checkbox).toBeChecked();
    await user.click(checkbox);
    expect(checkbox).not.toBeChecked();
    await user.click(screen.getByRole("button", { name: "Confirm swap" }));

    await waitFor(() => expect(postBody).toEqual({ clear_mbid: false }));
  });

  it("disables swapping when title and primary artist match after normalization", async () => {
    const sameTrack: Track = {
      ...trackAlpha,
      title: "Same Name",
      artists: [{ id: 1, name: " same   name " }],
    };
    server.use(http.get("*/apis/web/v1/track/20", () => HttpResponse.json(sameTrack)));

    renderWithProviders(<SwapTitleArtist id={20} />);

    expect(await screen.findByText("Track title and primary artist are the same.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Swap title and artist" })).toBeDisabled();
  });

  it("explains when the track has no primary artist", async () => {
    server.use(http.get("*/apis/web/v1/track/20", () => HttpResponse.json({ ...trackAlpha, artists: [] })));

    renderWithProviders(<SwapTitleArtist id={20} />);

    expect(await screen.findByText("This track has no primary artist to swap.")).toBeInTheDocument();
  });

  it("shows loading and query error states", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/track/20", async () => {
        await gate;
        return HttpResponse.json({ error: "track unavailable" }, { status: 500 });
      }),
    );

    renderWithProviders(<SwapTitleArtist id={20} />);

    expect(screen.getByText("Loading...")).toBeInTheDocument();
    release?.();

    expect(await screen.findByText("Error: track unavailable")).toBeInTheDocument();
  });

  it("shows the API error and keeps the confirmation open on failure", async () => {
    server.use(
      http.get("*/apis/web/v1/track/20", () => HttpResponse.json(trackAlpha)),
      http.post("*/apis/web/v1/track/20/swap", () =>
        HttpResponse.json({ error: "track cannot be swapped" }, { status: 400 }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<SwapTitleArtist id={20} />);

    await screen.findByText(/Swap the track title and primary artist in place/);
    await user.click(screen.getByRole("button", { name: "Swap title and artist" }));
    await user.click(screen.getByRole("button", { name: "Confirm swap" }));

    expect(await screen.findByText("track cannot be swapped")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Confirm swap" })).toBeInTheDocument();
    expect(screen.queryByText("Title and artist swapped.")).not.toBeInTheDocument();
  });
});
