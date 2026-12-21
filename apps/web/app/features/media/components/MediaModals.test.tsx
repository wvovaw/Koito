import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { MergeFunc } from "~/shared/api/operations";

import type { MergeSearchCleanerFunc } from "../model/selectors";

import { MediaModals } from "./MediaModals";

vi.mock("~/components/modals/AddListenModal", () => ({
  default: ({ open, trackid, setOpen }: { open: boolean; trackid: number; setOpen: (open: boolean) => void }) => (
    <div data-testid="add-listen" data-open={String(open)} data-track={trackid}>
      <button type="button" onClick={() => setOpen(false)}>
        close add listen
      </button>
    </div>
  ),
}));

vi.mock("./modals/DeleteModal", () => ({
  default: ({
    open,
    type,
    title,
    id,
    setOpen,
  }: {
    open: boolean;
    type: string;
    title: string;
    id: number;
    setOpen: (open: boolean) => void;
  }) => (
    <div data-testid="delete-modal" data-open={String(open)} data-type={type} data-title={title} data-id={id}>
      <button type="button" onClick={() => setOpen(false)}>
        close delete
      </button>
    </div>
  ),
}));

vi.mock("./modals/EditModal/EditModal", () => ({
  default: ({
    open,
    type,
    id,
    setOpen,
  }: {
    open: boolean;
    type: string;
    id: number;
    setOpen: (open: boolean) => void;
  }) => (
    <div data-testid="edit-modal" data-open={String(open)} data-type={type} data-id={id}>
      <button type="button" onClick={() => setOpen(false)}>
        close edit
      </button>
    </div>
  ),
}));

vi.mock("./modals/ImageReplaceModal", () => ({
  default: ({
    open,
    type,
    id,
    musicbrainzId,
    setOpen,
  }: {
    open: boolean;
    type: string;
    id: number;
    musicbrainzId: string | null;
    setOpen: (open: boolean) => void;
  }) => (
    <div data-testid="image-modal" data-open={String(open)} data-type={type} data-id={id} data-mbid={musicbrainzId}>
      <button type="button" onClick={() => setOpen(false)}>
        close image
      </button>
    </div>
  ),
}));

vi.mock("./modals/MergeModal", () => ({
  default: ({
    open,
    type,
    currentId,
    currentTitle,
    setOpen,
  }: {
    open: boolean;
    type: string;
    currentId: number;
    currentTitle: string;
    setOpen: (open: boolean) => void;
  }) => (
    <div
      data-testid="merge-modal"
      data-open={String(open)}
      data-type={type}
      data-id={currentId}
      data-title={currentTitle}
    >
      <button type="button" onClick={() => setOpen(false)}>
        close merge
      </button>
    </div>
  ),
}));

const mergeFunc: MergeFunc = vi.fn();
const mergeCleanerFunc: MergeSearchCleanerFunc = (results) => results;

const baseProps = {
  title: "Fixture Track",
  id: 20,
  imgItemId: 10,
  musicbrainzId: "mbid-1",
  mergeFunc,
  mergeCleanerFunc,
};

describe("MediaModals", () => {
  it("wires every modal kind, converts track image type to album, and closes through setOpen", async () => {
    const onClose = vi.fn();
    const { rerender } = render(<MediaModals {...baseProps} type="Track" activeModal="add-listen" onClose={onClose} />);

    expect(screen.getByTestId("add-listen")).toHaveAttribute("data-open", "true");
    expect(screen.getByTestId("add-listen")).toHaveAttribute("data-track", "20");
    expect(screen.getByTestId("edit-modal")).toHaveAttribute("data-type", "track");
    expect(screen.getByTestId("image-modal")).toHaveAttribute("data-type", "Album");
    expect(screen.getByTestId("image-modal")).toHaveAttribute("data-id", "10");
    expect(screen.getByTestId("merge-modal")).toHaveAttribute("data-type", "Track");
    expect(screen.getByTestId("merge-modal")).toHaveAttribute("data-title", "Fixture Track");
    expect(screen.getByTestId("delete-modal")).toHaveAttribute("data-type", "Track");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "close add listen" }));
    expect(onClose).toHaveBeenCalledTimes(1);

    rerender(<MediaModals {...baseProps} type="Album" activeModal="image" onClose={onClose} />);

    expect(screen.queryByTestId("add-listen")).not.toBeInTheDocument();
    expect(screen.getByTestId("image-modal")).toHaveAttribute("data-open", "true");
    expect(screen.getByTestId("image-modal")).toHaveAttribute("data-type", "Album");
    expect(screen.getByTestId("edit-modal")).toHaveAttribute("data-open", "false");
    expect(screen.getByTestId("merge-modal")).toHaveAttribute("data-open", "false");
    expect(screen.getByTestId("delete-modal")).toHaveAttribute("data-open", "false");
  });
});
