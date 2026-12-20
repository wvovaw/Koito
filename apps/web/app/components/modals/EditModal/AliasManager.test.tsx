import type { Alias } from "api/api";

import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { getAliases, setPrimaryAlias } from "api/api";
import { describe, expect, it, vi } from "vitest";

import { reloadPage } from "~/utils/pageReload";

import { renderWithProviders } from "../../../../test/render";
import AliasManager from "./AliasManager";

vi.mock("api/api", () => ({
  createAlias: vi.fn(),
  deleteAlias: vi.fn(),
  getAliases: vi.fn(),
  setPrimaryAlias: vi.fn(),
}));

vi.mock("~/utils/pageReload", () => ({
  reloadPage: vi.fn(),
}));

const initialAliases: Alias[] = [
  { id: 5, alias: "alpha", source: "Manual", is_primary: true },
  { id: 5, alias: "beta", source: "Manual", is_primary: false },
];

const updatedAliases: Alias[] = [
  { id: 5, alias: "alpha", source: "Manual", is_primary: false },
  { id: 5, alias: "beta", source: "Manual", is_primary: true },
];

describe("AliasManager", () => {
  it("invalidates the aliases query and renders refetched primary flags after Set Primary", async () => {
    vi.mocked(getAliases).mockResolvedValueOnce(initialAliases).mockResolvedValueOnce(updatedAliases);
    vi.mocked(setPrimaryAlias).mockResolvedValue(new Response(null, { status: 204 }));
    const user = userEvent.setup();

    const { queryClient } = renderWithProviders(<AliasManager type="album" id={5} />);

    expect(await screen.findByText(/beta/)).toBeInTheDocument();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const buttons = screen.getAllByRole("button", { name: "Set Primary" });
    expect(buttons[0]).toBeDisabled();
    expect(buttons[1]).toBeEnabled();

    await user.click(buttons[1]);

    await waitFor(() => expect(setPrimaryAlias).toHaveBeenCalledWith("album", 5, "beta"));
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["aliases", { type: "album", id: 5 }] });
    await waitFor(() => expect(getAliases).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Set Primary" })[0]).toBeEnabled());
    expect(screen.getAllByRole("button", { name: "Set Primary" })[1]).toBeDisabled();
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("shows the API error and does not refetch when Set Primary fails", async () => {
    vi.mocked(getAliases).mockResolvedValue(initialAliases);
    vi.mocked(setPrimaryAlias).mockResolvedValue(
      new Response(JSON.stringify({ error: "alias is protected" }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const user = userEvent.setup();

    renderWithProviders(<AliasManager type="album" id={5} />);

    await screen.findByText(/beta/);
    await user.click(screen.getAllByRole("button", { name: "Set Primary" })[1]);

    expect(await screen.findByText("alias is protected")).toBeInTheDocument();
    expect(getAliases).toHaveBeenCalledTimes(1);
    expect(reloadPage).not.toHaveBeenCalled();
  });
});
