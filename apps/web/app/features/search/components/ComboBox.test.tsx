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
});
