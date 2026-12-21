import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { artistAlpha } from "../../../../../../test/mocks/fixtures";
import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import ArtistManager from "./ArtistManager";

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
});
