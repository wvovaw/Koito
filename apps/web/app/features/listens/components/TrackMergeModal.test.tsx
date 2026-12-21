import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { renderWithRouter } from "../../../../test/render";
import TrackMergeModal from "./TrackMergeModal";

describe("TrackMergeModal", () => {
  it("opens the shared merge modal for the current track and forwards close", async () => {
    const onClose = vi.fn();
    renderWithRouter(() => <TrackMergeModal track={{ id: 20, title: "Fixture Track" }} onClose={onClose} />);

    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Merge Tracks" })).toBeInTheDocument();
    expect(screen.getByText("Fixture Track")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Close" }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
