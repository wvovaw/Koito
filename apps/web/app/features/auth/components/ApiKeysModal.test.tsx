import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import ApiKeysModal from "./ApiKeysModal";

describe("ApiKeysModal", () => {
  it("lists metadata without secrets and shows a newly created key once", async () => {
    const rawKey = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKL";
    const keys = [{ id: 1, label: "laptop", created_at: "2026-01-01T00:00:00Z" }];
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json(keys)),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        const created = { id: 2, label: body.label, created_at: "2026-02-01T00:00:00Z" };
        keys.push(created);
        return HttpResponse.json({ ...created, key: rawKey }, { status: 201 });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<ApiKeysModal />);

    expect(await screen.findByText("laptop")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Copy API key" })).not.toBeInTheDocument();
    expect(screen.queryByText(rawKey)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("New API key label"), "desktop");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(await screen.findByText(rawKey)).toBeInTheDocument();
    expect(screen.getByText(/will not be shown again/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy new API key" })).toBeInTheDocument();
    expect(await screen.findByText("desktop")).toBeInTheDocument();
    expect(screen.getAllByText(rawKey)).toHaveLength(1);
  });

  it("requires a label and shows create errors from the server", async () => {
    let postCount = 0;
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json([])),
      http.post("*/apis/web/v1/user/apikeys", () => {
        postCount += 1;
        return HttpResponse.json({ error: "label already used" }, { status: 400 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApiKeysModal />);

    const input = await screen.findByLabelText("New API key label");
    const create = screen.getByRole("button", { name: "Create" });

    await user.click(create);
    expect(await screen.findByText("a label must be provided")).toBeInTheDocument();
    expect(postCount).toBe(0);

    await user.type(input, "desktop");
    await user.click(create);
    expect(await screen.findByText("label already used")).toBeInTheDocument();
    expect(postCount).toBe(1);
  });

  it("shows API key list errors", async () => {
    server.use(http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithProviders(<ApiKeysModal />);

    expect(await screen.findByText("Error: boom")).toBeInTheDocument();
  });

  it("keeps create disabled while the request is pending", async () => {
    let releaseCreate: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      releaseCreate = resolve;
    });
    const rawKey = "pending_api_key_value";
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json([])),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        await gate;
        return HttpResponse.json(
          { id: 2, key: rawKey, label: body.label, user_id: 1, created_at: "2026-02-01T00:00:00Z" },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApiKeysModal />);

    const input = await screen.findByLabelText("New API key label");
    await user.type(input, "desktop");
    const create = screen.getByRole("button", { name: "Create" });
    await user.click(create);

    expect(create).toBeDisabled();
    releaseCreate?.();

    expect(await screen.findByText(rawKey)).toBeInTheDocument();
    await waitFor(() => expect(create).toBeEnabled());
  });

  it("asks for confirmation before deleting and hides the one-time key afterwards", async () => {
    const rawKey = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKL";
    let keys = [{ id: 1, label: "laptop", created_at: "2026-01-01T00:00:00Z" }];
    const deleted: number[] = [];
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json(keys)),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        const created = { id: 2, label: body.label, created_at: "2026-02-01T00:00:00Z" };
        keys = [...keys, created];
        return HttpResponse.json({ ...created, key: rawKey }, { status: 201 });
      }),
      http.delete("*/apis/web/v1/user/apikeys/:id", ({ params }) => {
        const id = Number(params.id);
        deleted.push(id);
        keys = keys.filter((key) => key.id !== id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApiKeysModal />);

    expect(await screen.findByText("laptop")).toBeInTheDocument();
    await user.type(screen.getByLabelText("New API key label"), "desktop");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText(rawKey)).toBeInTheDocument();
    expect(await screen.findByText("desktop")).toBeInTheDocument();

    const row = screen.getByText("desktop").closest("div.flex");
    expect(row).not.toBeNull();
    if (!(row instanceof HTMLElement)) throw new Error("API key row not found");
    const deleteButton = within(row).getByRole("button", { name: "Delete API key" });

    await user.click(deleteButton);
    expect(screen.getByText("Are you sure?")).toBeInTheDocument();
    expect(deleted).toEqual([]);

    await user.click(deleteButton);
    await waitFor(() => expect(deleted).toEqual([2]));
    await waitFor(() => expect(screen.queryByText(rawKey)).not.toBeInTheDocument());
    expect(screen.queryByText(/Copy this API key now/i)).not.toBeInTheDocument();
  });

  it("shows delete errors and keeps the key listed", async () => {
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () =>
        HttpResponse.json([{ id: 1, label: "laptop", created_at: "2026-01-01T00:00:00Z" }]),
      ),
      http.delete("*/apis/web/v1/user/apikeys/:id", () =>
        HttpResponse.json({ error: "cannot delete key" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApiKeysModal />);

    expect(await screen.findByText("laptop")).toBeInTheDocument();
    const deleteButton = screen.getByRole("button", { name: "Delete API key" });
    await user.click(deleteButton);
    await user.click(deleteButton);

    expect(await screen.findByText("cannot delete key")).toBeInTheDocument();
    expect(screen.getByText("laptop")).toBeInTheDocument();
  });

  it("shows a loading state while the key list is pending", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/user/apikeys", async () => {
        await gate;
        return HttpResponse.json([]);
      }),
    );

    renderWithProviders(<ApiKeysModal />);

    expect(screen.getByText("Loading...")).toBeInTheDocument();
    release?.();

    expect(await screen.findByLabelText("New API key label")).toBeInTheDocument();
  });

  it("copies the newly created key and shows copied feedback", async () => {
    const rawKey = "copied_api_key_value";
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json([])),
      http.post("*/apis/web/v1/user/apikeys", async ({ request }) => {
        const body = (await request.json()) as { label: string };
        return HttpResponse.json(
          { id: 2, key: rawKey, label: body.label, user_id: 1, created_at: "2026-02-01T00:00:00Z" },
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue(undefined);
    renderWithProviders(<ApiKeysModal />);

    await user.type(await screen.findByLabelText("New API key label"), "desktop");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText(rawKey)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Copy new API key" }));

    expect(writeText).toHaveBeenCalledWith(rawKey);
    expect(screen.getByText("Copied!")).toBeInTheDocument();
  });
});
