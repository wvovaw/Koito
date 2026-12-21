import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { artistAlpha } from "../../../../../../test/mocks/fixtures";
import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import ArtistManager from "./ArtistManager";

const artistTwo = { ...artistAlpha, id: 2, name: "Fixture Artist Beta", is_primary: false, all_time_rank: 2 };

describe("ArtistManager", () => {
  it("loads track artists through the typed client and updates the primary artist", async () => {
    let getCount = 0;
    let patchBody: unknown;
    let patchPath = "";
    server.use(
      http.get("*/apis/web/v1/track/20/artists", () => {
        getCount += 1;
        return HttpResponse.json([{ ...artistAlpha, is_primary: false }]);
      }),
      http.patch("*/apis/web/v1/track/20/artists/1", async ({ request }) => {
        patchPath = new URL(request.url).pathname;
        patchBody = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderWithProviders(<ArtistManager type="track" id={20} />);

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(getCount).toBe(1);

    await userEvent.setup().click(screen.getByRole("button", { name: "Set Primary" }));

    await waitFor(() => expect(patchBody).toEqual({ is_primary: true }));
    expect(patchPath).toBe("/apis/web/v1/track/20/artists/1");
    await waitFor(() => expect(getCount).toBe(2));
  });

  it("loads album artists through the album endpoint", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/album/5/artists", ({ request }) => {
        requests.push(new URL(request.url).pathname);
        return HttpResponse.json([artistAlpha]);
      }),
    );

    renderWithProviders(<ArtistManager type="album" id={5} />);

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(requests).toEqual(["/apis/web/v1/album/5/artists"]);
    expect(screen.queryByRole("button", { name: "Remove artist" })).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Add an artist" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Submit" })).not.toBeInTheDocument();
  });

  it("shows the API error message when a mutation fails", async () => {
    server.use(
      http.get("*/apis/web/v1/track/20/artists", () => HttpResponse.json([{ ...artistAlpha, is_primary: false }])),
      http.patch("*/apis/web/v1/track/20/artists/1", () =>
        HttpResponse.json({ error: "cannot set primary" }, { status: 400 }),
      ),
    );

    renderWithProviders(<ArtistManager type="track" id={20} />);

    await userEvent.setup().click(await screen.findByRole("button", { name: "Set Primary" }));

    expect(await screen.findByText("cannot set primary")).toBeInTheDocument();
  });

  it("shows loading while fetching and surfaces list errors", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/track/20/artists", async () => {
        await gate;
        return HttpResponse.json({ error: "artists unavailable" }, { status: 500 });
      }),
    );

    renderWithProviders(<ArtistManager type="track" id={20} />);

    expect(screen.getByText("Loading...")).toBeInTheDocument();
    release?.();

    expect(await screen.findByText("Error: artists unavailable")).toBeInTheDocument();
  });

  it("adds a selected artist to a track and disables controls while pending", async () => {
    let getCount = 0;
    let postBody: unknown;
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/track/20/artists", () => {
        getCount += 1;
        return HttpResponse.json([artistAlpha]);
      }),
      http.get("*/apis/web/v1/search", () => HttpResponse.json({ artists: [artistTwo], albums: [], tracks: [] })),
      http.post("*/apis/web/v1/track/20/artists", async ({ request }) => {
        postBody = await request.json();
        await gate;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ArtistManager type="track" id={20} />);

    await screen.findByText("Fixture Artist Alpha");
    const submit = screen.getByRole("button", { name: "Submit" });
    await user.click(submit);
    expect(await screen.findByText("no artist selected")).toBeInTheDocument();
    expect(postBody).toBeUndefined();

    await user.type(screen.getByRole("combobox", { name: "Add an artist" }), "beta");
    await user.click(await screen.findByRole("option", { name: "Fixture Artist Beta" }));
    await user.click(submit);

    await waitFor(() => expect(postBody).toEqual({ artist_ids: [2] }));
    expect(submit).toBeDisabled();
    release?.();

    await waitFor(() => expect(getCount).toBe(2));
    await waitFor(() => expect(submit).toBeEnabled());
  });

  it("removes a non-primary track artist after confirmation and refetches", async () => {
    let artists = [{ ...artistAlpha, is_primary: true }, artistTwo];
    let getCount = 0;
    const deletedPaths: string[] = [];
    server.use(
      http.get("*/apis/web/v1/track/20/artists", () => {
        getCount += 1;
        return HttpResponse.json(artists);
      }),
      http.delete("*/apis/web/v1/track/20/artists/:artistId", ({ params, request }) => {
        const artistId = Number(params.artistId);
        deletedPaths.push(new URL(request.url).pathname);
        artists = artists.filter((artist) => artist.id !== artistId);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ArtistManager type="track" id={20} />);

    await screen.findByText("Fixture Artist Alpha");
    const removeButtons = screen.getAllByRole("button", { name: "Remove artist" });
    expect(removeButtons[0]).toBeDisabled();
    expect(removeButtons[1]).toBeEnabled();

    await user.click(removeButtons[1]);
    expect(screen.getByText("Are you sure?")).toBeInTheDocument();
    expect(deletedPaths).toEqual([]);

    await user.click(removeButtons[1]);

    await waitFor(() => expect(deletedPaths).toEqual(["/apis/web/v1/track/20/artists/2"]));
    await waitFor(() => expect(getCount).toBe(2));
    await waitFor(() => expect(screen.queryByText("Fixture Artist Beta")).not.toBeInTheDocument());
  });
});
