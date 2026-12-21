import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { createRoutesStub, useParams } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { MergeFunc } from "~/shared/api/operations";

import { reloadPage } from "~/shared/lib/pageReload";

import { createTestQueryClient } from "../../../../../test/render";
import MergeModal from "./MergeModal";

vi.mock("../MergeComboBox", () => ({
  default: ({ onSelect }: { onSelect: (target: { id: number; title: string } | null) => void }) => (
    <button type="button" onClick={() => onSelect({ id: 2, title: "Target" })}>
      Pick target
    </button>
  ),
}));

vi.mock("~/shared/lib/pageReload", () => ({
  reloadPage: vi.fn(),
}));

function RouteHeading({ label }: { label: string }) {
  const { id } = useParams();
  return (
    <h1>
      {label} route {id}
    </h1>
  );
}

function renderMergeModal(props: { type: string; currentId?: number; currentTitle?: string; mergeFunc: MergeFunc }) {
  let loaderCalls = 0;
  const setOpen = vi.fn();
  const queryClient = createTestQueryClient();

  function Host() {
    return (
      <MergeModal
        open={true}
        setOpen={setOpen}
        type={props.type}
        currentId={props.currentId ?? 1}
        currentTitle={props.currentTitle ?? "Current"}
        mergeFunc={props.mergeFunc}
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
    { path: "/album/:id", Component: () => <RouteHeading label="Album" /> },
    { path: "/track/:id", Component: () => <RouteHeading label="Track" /> },
  ]);

  const result = render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={["/"]} />
    </QueryClientProvider>,
  );

  return { ...result, queryClient, setOpen, loaderCalls: () => loaderCalls };
}

beforeEach(() => {
  vi.mocked(reloadPage).mockClear();
});

describe("MergeModal", () => {
  it("revalidates and invalidates instead of reloading after a reversed merge", async () => {
    const mergeFunc = vi.fn(async () => undefined);
    const user = userEvent.setup();
    const { queryClient, setOpen, loaderCalls } = renderMergeModal({ type: "Album", mergeFunc });

    expect(await screen.findByText("Merge Albums")).toBeInTheDocument();
    expect(loaderCalls()).toBe(1);
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByRole("button", { name: "Reverse merge order" }));
    await user.click(screen.getByRole("button", { name: "Merge Items" }));

    await waitFor(() => expect(mergeFunc).toHaveBeenCalledWith(2, 1, { replaceImage: false, createRedirect: false }));
    await waitFor(() => expect(loaderCalls()).toBe(2));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
    expect(reloadPage).not.toHaveBeenCalled();
  });

  it("merges into the selected album with replace-image enabled and navigates to it", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const mergeFunc = vi.fn(async () => {
      await gate;
      return undefined;
    });
    const user = userEvent.setup();
    const { queryClient, setOpen } = renderMergeModal({ type: "Album", mergeFunc });

    expect(await screen.findByText("Merge Albums")).toBeInTheDocument();
    const mergeButton = screen.getByRole("button", { name: "Merge Items" });
    expect(mergeButton).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByLabelText("Replace image"));
    expect(mergeButton).toBeEnabled();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.click(mergeButton);

    expect(mergeButton).toBeDisabled();
    await waitFor(() => expect(mergeFunc).toHaveBeenCalledWith(1, 2, { replaceImage: true, createRedirect: false }));
    release?.();

    expect(await screen.findByRole("heading", { name: "Album route 2" })).toBeInTheDocument();
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
  });

  it("sends the track redirect option and navigates to the target track", async () => {
    const mergeFunc = vi.fn(async () => undefined);
    const user = userEvent.setup();
    const { queryClient, setOpen } = renderMergeModal({
      type: "Track",
      currentId: 1,
      currentTitle: "Current Track",
      mergeFunc,
    });

    expect(await screen.findByText("Merge Tracks")).toBeInTheDocument();
    const redirect = screen.getByLabelText("Redirect future scrobbles to the kept track");
    expect(redirect).toBeChecked();
    expect(screen.queryByLabelText("Replace image")).not.toBeInTheDocument();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByRole("button", { name: "Merge Items" }));

    await waitFor(() => expect(mergeFunc).toHaveBeenCalledWith(1, 2, { replaceImage: false, createRedirect: true }));
    expect(await screen.findByRole("heading", { name: "Track route 2" })).toBeInTheDocument();
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(setOpen).toHaveBeenCalledWith(false);
  });

  it("shows a warning and waits for Continue before finishing a conflicted merge", async () => {
    const mergeFunc = vi.fn(async () => ({ conflicting_listens: 2, message: "2 listens conflict" }));
    const user = userEvent.setup();
    const { queryClient, setOpen } = renderMergeModal({ type: "Album", mergeFunc });

    expect(await screen.findByText("Merge Albums")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByRole("button", { name: "Merge Items" }));

    expect(await screen.findByText("2 listens conflict")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Merge Items" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Album route 2" })).not.toBeInTheDocument();
    expect(setOpen).not.toHaveBeenCalled();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");

    await user.click(screen.getByRole("button", { name: "Continue" }));

    await waitFor(() => expect(setOpen).toHaveBeenCalledWith(false));
    expect(invalidateSpy).toHaveBeenCalledWith();
    expect(await screen.findByRole("heading", { name: "Album route 2" })).toBeInTheDocument();
  });

  it("shows merge errors and keeps the modal open for a retry", async () => {
    const mergeFunc = vi.fn(async () => {
      throw new Error("merge failed");
    });
    const user = userEvent.setup();
    const { setOpen } = renderMergeModal({ type: "Album", mergeFunc });

    expect(await screen.findByText("Merge Albums")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByRole("button", { name: "Merge Items" }));

    expect(await screen.findByText("merge failed")).toBeInTheDocument();
    expect(screen.getByText("Merge Albums")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Merge Items" })).toBeEnabled();
    expect(setOpen).not.toHaveBeenCalled();
    expect(screen.queryByRole("heading", { name: "Album route 2" })).not.toBeInTheDocument();
  });

  it("resets the selected target and options when closed", async () => {
    const mergeFunc = vi.fn(async () => undefined);

    function Harness() {
      const [open, setOpen] = useState(true);
      return (
        <>
          <button type="button" onClick={() => setOpen(true)}>
            Open merge
          </button>
          <MergeModal
            open={open}
            setOpen={setOpen}
            type="Track"
            currentId={1}
            currentTitle="Current Track"
            mergeFunc={mergeFunc}
            mergeCleanerFunc={(r) => r}
          />
        </>
      );
    }

    const Stub = createRoutesStub([{ path: "/", Component: Harness }]);
    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <Stub initialEntries={["/"]} />
      </QueryClientProvider>,
    );

    const user = userEvent.setup();
    expect(await screen.findByText("Merge Tracks")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Pick target" }));
    await user.click(screen.getByLabelText("Redirect future scrobbles to the kept track"));
    expect(screen.getByRole("button", { name: "Merge Items" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

    await user.click(screen.getByRole("button", { name: "Open merge" }));
    expect(await screen.findByText("Merge Tracks")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Merge Items" })).toBeDisabled();
    expect(screen.getByLabelText("Redirect future scrobbles to the kept track")).toBeChecked();
  });
});
