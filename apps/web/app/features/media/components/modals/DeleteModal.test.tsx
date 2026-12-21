import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import { server } from "../../../../../test/mocks/server";
import { createTestQueryClient } from "../../../../../test/render";
import DeleteModal from "./DeleteModal";

function renderDeleteModal(type: string, id = 10) {
  const queryClient = createTestQueryClient();
  const setOpen = vi.fn();
  const Stub = createRoutesStub([
    { path: "/", Component: () => <p>Previous page</p> },
    {
      path: "/item",
      Component: () => <DeleteModal open setOpen={setOpen} title="Fixture" id={id} type={type} />,
    },
  ]);
  const result = render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={["/", "/item"]} initialIndex={1} />
    </QueryClientProvider>,
  );
  return { ...result, queryClient, setOpen };
}

describe("DeleteModal", () => {
  it.each([
    ["artist", 7, "/apis/web/v1/artist/7"],
    ["album", 5, "/apis/web/v1/album/5"],
    ["track", 20, "/apis/web/v1/track/20"],
  ] as const)(
    "deletes a %s through the typed endpoint, invalidates queries, and navigates back",
    async (type, id, path) => {
      const requests: string[] = [];
      server.use(
        http.delete(`*/apis/web/v1/${type}/${id}`, ({ request }) => {
          requests.push(new URL(request.url).pathname);
          return new HttpResponse(null, { status: 204 });
        }),
      );
      const user = userEvent.setup();
      const { queryClient } = renderDeleteModal(type, id);
      const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

      expect(screen.getByRole("heading", { name: 'Delete "Fixture"?' })).toBeInTheDocument();
      expect(screen.getByText("This action is irreversible!")).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "Yes, Delete It" }));

      expect(await screen.findByText("Previous page")).toBeInTheDocument();
      expect(requests).toEqual([path]);
      expect(invalidateSpy).toHaveBeenCalledWith();
    },
  );

  it("keeps the modal open and re-enables delete when the request fails", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.delete("*/apis/web/v1/album/5", async () => {
        await gate;
        return HttpResponse.json({ error: "cannot delete album" }, { status: 500 });
      }),
    );
    const user = userEvent.setup();
    const { queryClient } = renderDeleteModal("album", 5);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const button = screen.getByRole("button", { name: "Yes, Delete It" });

    await user.click(button);
    expect(button).toBeDisabled();
    release?.();

    await waitFor(() => expect(button).toBeEnabled());
    expect(screen.queryByText("Previous page")).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: 'Delete "Fixture"?' })).toBeInTheDocument();
    expect(invalidateSpy).not.toHaveBeenCalled();
  });

  it("closes through the modal close button", async () => {
    const { setOpen } = renderDeleteModal("album", 5);

    await userEvent.setup().click(screen.getByRole("button", { name: "Close" }));

    expect(setOpen).toHaveBeenCalledWith(false);
  });
});
