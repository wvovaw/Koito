import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { searchResponseFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import MergeComboBox from "./MergeComboBox";

describe("MergeComboBox", () => {
  it("searches, renders option details, selects a target and clears it on edit", async () => {
    const onSelect = vi.fn();
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        requests.push(new URL(request.url).searchParams.get("q") ?? "");
        return HttpResponse.json(searchResponseFixture);
      }),
    );

    renderWithProviders(<MergeComboBox type="Album" currentId={10} filterFunction={(r) => r} onSelect={onSelect} />);

    const input = screen.getByRole("combobox", { name: "Search for an album" });
    const user = userEvent.setup();

    await user.type(input, "alpha");

    const option = await screen.findByRole("option", { name: /Fixture Album Alpha/ });
    expect(screen.getByRole("option", { name: /Fixture Artist Alpha/ })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: /Fixture Track Alpha/ })).toBeInTheDocument();
    await waitFor(() => expect(requests).toContain("alpha"));

    await user.click(option);

    expect(onSelect).toHaveBeenCalledWith({ id: 10, title: "Fixture Album Alpha" });
    expect(input).toHaveValue("Fixture Album Alpha");

    await user.type(input, "!");
    expect(onSelect).toHaveBeenLastCalledWith(null);
  });
});
