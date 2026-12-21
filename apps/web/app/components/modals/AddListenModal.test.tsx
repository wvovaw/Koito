import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "../../../test/mocks/server";
import { renderWithProviders } from "../../../test/render";
import AddListenModal from "./AddListenModal";

function renderModal(setOpen = vi.fn()) {
  return { setOpen, ...renderWithProviders(<AddListenModal open setOpen={setOpen} trackid={20} />) };
}

describe("AddListenModal", () => {
  it("prefills the current time, submits the edited timestamp, invalidates queries and closes", async () => {
    const bodies: unknown[] = [];
    let resolveListen!: (response: Response) => void;
    server.use(
      http.post("*/apis/web/v1/listens", async ({ request }) => {
        bodies.push(await request.json());
        return new Promise<Response>((resolve) => {
          resolveListen = resolve;
        });
      }),
    );

    const { setOpen, queryClient } = renderModal();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const input = screen.getByLabelText<HTMLInputElement>("Listen time");
    expect(input.value).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);

    const editedValue = "2026-01-02T03:04";
    fireEvent.change(input, { target: { value: editedValue } });
    expect(input).toHaveValue(editedValue);

    const user = userEvent.setup();
    const submit = screen.getByRole("button", { name: "Submit" });
    await user.click(submit);
    expect(submit).toBeDisabled();

    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]).toEqual({
      track_id: 20,
      unix: Math.floor(new Date(editedValue).getTime() / 1000),
      client: "Koito Web UI",
    });

    resolveListen(new HttpResponse(null, { status: 201 }));
    await waitFor(() => expect(setOpen).toHaveBeenCalledWith(false));
    expect(invalidate).toHaveBeenCalled();
  });

  it("shows the API error and keeps the modal open", async () => {
    server.use(
      http.post("*/apis/web/v1/listens", () => HttpResponse.json({ error: "already listened" }, { status: 409 })),
    );

    const { setOpen } = renderModal();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "Submit" }));

    expect(await screen.findByText("already listened")).toBeInTheDocument();
    expect(setOpen).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Submit" })).toBeEnabled();
  });

  it("closes through the modal close button", async () => {
    const { setOpen } = renderModal();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "Close" }));

    expect(setOpen).toHaveBeenCalledWith(false);
  });
});
