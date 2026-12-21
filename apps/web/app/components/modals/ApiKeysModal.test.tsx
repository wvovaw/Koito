import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "../../../test/mocks/server";
import { renderWithProviders } from "../../../test/render";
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
});
