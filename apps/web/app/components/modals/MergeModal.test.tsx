import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import { reloadPage } from "~/utils/pageReload";

import { createTestQueryClient } from "../../../test/render";
import MergeModal from "./MergeModal";

vi.mock("../MergeComboBox", () => ({
  default: ({ onSelect }: { onSelect: (target: { id: number; title: string } | null) => void }) => (
    <button type="button" onClick={() => onSelect({ id: 2, title: "Target" })}>
      Pick target
    </button>
  ),
}));

vi.mock("~/utils/pageReload", () => ({
  reloadPage: vi.fn(),
}));

describe("MergeModal", () => {
  it("revalidates and invalidates instead of reloading after a reversed merge", async () => {
    let loaderCalls = 0;
    const setOpen = vi.fn();
    const mergeFunc = vi.fn(async () => new Response(null, { status: 204 }));
    const queryClient = createTestQueryClient();
    const user = userEvent.setup();

    function Host() {
      return (
        <MergeModal
          open={true}
          setOpen={setOpen}
          type="Album"
          currentId={1}
          currentTitle="Current"
          mergeFunc={mergeFunc}
          mergeCleanerFunc={(r) => r}
        />
      );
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

    expect(await screen.findByText("Merge Albums")).toBeInTheDocument();
    expect(loaderCalls).toBe(1);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByRole("button", { name: "Reverse merge order" }));
    await user.click(screen.getByRole("button", { name: "Merge Items" }));

    await waitFor(() => expect(mergeFunc).toHaveBeenCalledWith(2, 1, { replaceImage: false, createRedirect: false }));
    await waitFor(() => expect(loaderCalls).toBe(2));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
    expect(reloadPage).not.toHaveBeenCalled();
  });
});
