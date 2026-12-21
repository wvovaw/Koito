import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import type { Alias } from "~/shared/api/client";

import { server } from "../../../../../../test/mocks/server";
import { renderWithProviders } from "../../../../../../test/render";
import AliasManager from "./AliasManager";

const initialAliases: Alias[] = [
  { id: 5, alias: "alpha", source: "Manual", is_primary: true },
  { id: 5, alias: "beta", source: "Manual", is_primary: false },
];

function renderAliasManager() {
  return renderWithProviders(<AliasManager type="album" id={5} />);
}

describe("AliasManager", () => {
  it("invalidates the aliases query and renders refetched primary flags after Set Primary", async () => {
    let getCount = 0;
    let primary = "alpha";
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => {
        getCount += 1;
        const aliases = initialAliases.map((alias) => ({ ...alias, is_primary: alias.alias === primary }));
        return HttpResponse.json(aliases);
      }),
      http.patch("*/apis/web/v1/album/5/aliases/primary", async ({ request }) => {
        const body = (await request.json()) as { alias: string };
        primary = body.alias;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const user = userEvent.setup();
    const { queryClient } = renderAliasManager();

    expect(await screen.findByText(/beta/)).toBeInTheDocument();
    expect(getCount).toBe(1);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const buttons = screen.getAllByRole("button", { name: "Set Primary" });
    expect(buttons[0]).toBeDisabled();
    expect(buttons[1]).toBeEnabled();

    await user.click(buttons[1]);

    await waitFor(() =>
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["aliases", { type: "album", id: 5 }] }),
    );
    await waitFor(() => expect(getCount).toBe(2));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Set Primary" })[0]).toBeEnabled());
    expect(screen.getAllByRole("button", { name: "Set Primary" })[1]).toBeDisabled();
  });

  it("shows the API error and does not refetch when Set Primary fails", async () => {
    let getCount = 0;
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => {
        getCount += 1;
        return HttpResponse.json(initialAliases);
      }),
      http.patch("*/apis/web/v1/album/5/aliases/primary", () =>
        HttpResponse.json({ error: "alias is protected" }, { status: 400 }),
      ),
    );
    const user = userEvent.setup();

    renderAliasManager();

    await screen.findByText(/beta/);
    await user.click(screen.getAllByRole("button", { name: "Set Primary" })[1]);

    expect(await screen.findByText("alias is protected")).toBeInTheDocument();
    expect(getCount).toBe(1);
  });
});
