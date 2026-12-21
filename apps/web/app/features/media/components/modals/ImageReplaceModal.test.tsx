import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import { replaceImage } from "~/shared/api/operations";
import { reloadPage } from "~/shared/lib/pageReload";

import { createTestQueryClient } from "../../../../../test/render";
import ImageReplaceModal from "./ImageReplaceModal";

vi.mock("~/shared/api/operations", () => ({
  replaceImage: vi.fn(),
}));

vi.mock("~/shared/lib/pageReload", () => ({
  reloadPage: vi.fn(),
}));

describe("ImageReplaceModal", () => {
  it("revalidates the route and invalidates queries instead of reloading the page", async () => {
    let loaderCalls = 0;
    const setOpen = vi.fn();
    const queryClient = createTestQueryClient();
    vi.mocked(replaceImage).mockResolvedValue({ success: true, image: "image-id" });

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

    await waitFor(() => expect(replaceImage).toHaveBeenCalledWith("album", 5, expect.any(FormData)));
    await waitFor(() => expect(loaderCalls).toBe(2));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
    expect(reloadPage).not.toHaveBeenCalled();
  });
});
