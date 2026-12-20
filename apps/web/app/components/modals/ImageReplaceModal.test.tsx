import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { replaceImage } from "api/api";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import { reloadPage } from "~/utils/pageReload";

import { createTestQueryClient } from "../../../test/render";
import ImageReplaceModal from "./ImageReplaceModal";

vi.mock("api/api", () => ({
  replaceImage: vi.fn(),
}));

vi.mock("~/utils/pageReload", () => ({
  reloadPage: vi.fn(),
}));

describe("ImageReplaceModal", () => {
  it("revalidates the route and invalidates queries instead of reloading the page", async () => {
    let loaderCalls = 0;
    const setOpen = vi.fn();
    const queryClient = createTestQueryClient();
    vi.mocked(replaceImage).mockResolvedValue(new Response(null, { status: 204 }));

    function Host() {
      return <ImageReplaceModal type="Album" id={5} open={true} setOpen={setOpen} />;
    }

    const Stub = createRoutesStub([
      {
        path: "/",
        Component: Host,
        loader: () => {
          loaderCalls += 1;
          return null;
        },
      },
    ]);

    render(
      <QueryClientProvider client={queryClient}>
        <Stub initialEntries={["/"]} />
      </QueryClientProvider>,
    );

    const input = await screen.findByLabelText("Image URL");
    expect(loaderCalls).toBe(1);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    await user.type(input, "https://example.com/cover.png");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    await waitFor(() => expect(replaceImage).toHaveBeenCalledWith("album", "5", expect.any(FormData)));
    await waitFor(() => expect(loaderCalls).toBe(2));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
    expect(reloadPage).not.toHaveBeenCalled();
  });
});
