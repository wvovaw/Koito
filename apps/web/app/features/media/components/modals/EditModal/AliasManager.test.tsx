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

  it("shows loading while the alias list is fetched and surfaces list errors", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", async () => {
        await gate;
        return HttpResponse.json({ error: "aliases unavailable" }, { status: 500 });
      }),
    );

    renderAliasManager();

    expect(screen.getByText("Loading...")).toBeInTheDocument();
    release?.();

    expect(await screen.findByText("Error: aliases unavailable")).toBeInTheDocument();
  });

  it("validates and creates a new alias, clears the input, and refetches", async () => {
    let aliases = initialAliases.map((alias) => ({ ...alias }));
    let getCount = 0;
    let postBody: unknown;
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => {
        getCount += 1;
        return HttpResponse.json(aliases);
      }),
      http.post("*/apis/web/v1/album/5/aliases", async ({ request }) => {
        postBody = await request.json();
        const alias = (postBody as { alias: string }).alias;
        aliases = [...aliases, { id: 5, alias, source: "Manual", is_primary: false }];
        return new HttpResponse(null, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderAliasManager();

    await screen.findByText(/beta/);
    const input = screen.getByLabelText("New alias");
    const submit = screen.getByRole("button", { name: "Submit" });

    await user.click(submit);
    expect(await screen.findByText("no input")).toBeInTheDocument();
    expect(postBody).toBeUndefined();

    await user.type(input, "gamma");
    await user.click(submit);

    await waitFor(() => expect(postBody).toEqual({ alias: "gamma" }));
    expect(await screen.findByText(/gamma/)).toBeInTheDocument();
    expect(input).toHaveValue("");
    await waitFor(() => expect(getCount).toBe(2));
  });

  it("deletes a non-primary alias only after confirmation and refetches", async () => {
    let aliases = initialAliases.map((alias) => ({ ...alias }));
    let getCount = 0;
    let deleteBody: unknown;
    let deleteCount = 0;
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => {
        getCount += 1;
        return HttpResponse.json(aliases);
      }),
      http.delete("*/apis/web/v1/album/5/aliases", async ({ request }) => {
        deleteCount += 1;
        deleteBody = await request.json();
        const alias = (deleteBody as { alias: string }).alias;
        aliases = aliases.filter((item) => item.alias !== alias);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderAliasManager();

    await screen.findByText(/beta/);
    const deleteButtons = screen.getAllByRole("button", { name: "Delete alias" });
    expect(deleteButtons[0]).toBeDisabled();
    expect(deleteButtons[1]).toBeEnabled();

    await user.click(deleteButtons[1]);
    expect(screen.getByText("Are you sure?")).toBeInTheDocument();
    expect(deleteCount).toBe(0);

    await user.click(deleteButtons[1]);

    await waitFor(() => expect(deleteBody).toEqual({ alias: "beta" }));
    await waitFor(() => expect(getCount).toBe(2));
    await waitFor(() => expect(screen.queryByText(/beta/)).not.toBeInTheDocument());
  });

  it("shows create errors and keeps the entered alias", async () => {
    server.use(
      http.get("*/apis/web/v1/album/5/aliases", () => HttpResponse.json(initialAliases)),
      http.post("*/apis/web/v1/album/5/aliases", () =>
        HttpResponse.json({ error: "alias already exists" }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderAliasManager();

    await screen.findByText(/beta/);
    const input = screen.getByLabelText("New alias");
    await user.type(input, "alpha");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    expect(await screen.findByText("alias already exists")).toBeInTheDocument();
    expect(input).toHaveValue("alpha");
  });
});
