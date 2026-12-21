import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { artistAlpha, searchResponseFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import ComboBox from "./ComboBox";

describe("ComboBox", () => {
  it("searches, filters results and passes the selected typed item to onSelection", async () => {
    const onSelection = vi.fn();
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        requests.push(new URL(request.url).searchParams.get("q") ?? "");
        return HttpResponse.json(searchResponseFixture);
      }),
    );

    renderWithProviders(
      <ComboBox
        onSelection={onSelection}
        filterFunction={(r) => ({
          ...r,
          albums: [],
          tracks: [],
        })}
      />,
    );

    const input = screen.getByRole("combobox", { name: "Add an artist" });
    const user = userEvent.setup();

    await user.type(input, "alpha");

    const option = await screen.findByRole("option", { name: "Fixture Artist Alpha" });
    expect(screen.queryByRole("option", { name: "Fixture Album Alpha" })).not.toBeInTheDocument();
    await waitFor(() => expect(requests).toContain("alpha"));

    await user.click(option);

    expect(onSelection).toHaveBeenCalledWith(artistAlpha);
    expect(input).toHaveValue("Fixture Artist Alpha");
  });

  it("selects and labels albums and tracks with their specific item keys", async () => {
    const onSelection = vi.fn();
    server.use(
      http.get("*/apis/web/v1/search", () =>
        HttpResponse.json({ artists: [], albums: [searchResponseFixture.albums?.[0]], tracks: [] }),
      ),
    );

    const { unmount } = renderWithProviders(
      <ComboBox onSelection={onSelection} filterFunction={(r) => ({ ...r, artists: [], tracks: [] })} />,
    );
    const user = userEvent.setup();
    const albumInput = screen.getByRole("combobox", { name: "Add an artist" });
    await user.type(albumInput, "album");
    await user.click(await screen.findByRole("option", { name: "Fixture Album Alpha" }));
    expect(onSelection).toHaveBeenCalledWith(searchResponseFixture.albums?.[0]);
    expect(albumInput).toHaveValue("Fixture Album Alpha");
    unmount();

    onSelection.mockClear();
    server.use(
      http.get("*/apis/web/v1/search", () =>
        HttpResponse.json({ artists: [], albums: [], tracks: [searchResponseFixture.tracks?.[0]] }),
      ),
    );
    renderWithProviders(
      <ComboBox onSelection={onSelection} filterFunction={(r) => ({ ...r, artists: [], albums: [] })} />,
    );
    const trackInput = screen.getByRole("combobox", { name: "Add an artist" });
    await user.type(trackInput, "track");
    await user.click(await screen.findByRole("option", { name: "Fixture Track Alpha" }));
    expect(onSelection).toHaveBeenCalledWith(searchResponseFixture.tracks?.[0]);
    expect(trackInput).toHaveValue("Fixture Track Alpha");
  });
});
