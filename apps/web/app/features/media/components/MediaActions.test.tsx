import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { MediaModalKind } from "./MediaModals";

import { renderWithProviders } from "../../../../test/render";
import { MediaActions } from "./MediaActions";

function renderActions(type: "Artist" | "Album" | "Track") {
  const onOpenModal = vi.fn<(kind: MediaModalKind) => void>();
  renderWithProviders(<MediaActions type={type} iconSize={30} onOpenModal={onOpenModal} />);
  return { onOpenModal };
}

describe("MediaActions", () => {
  it("opens the add-listen modal from the track action", async () => {
    const { onOpenModal } = renderActions("Track");

    const user = userEvent.setup();
    expect(screen.queryByRole("button", { name: "Replace Image" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add Listen" }));

    expect(onOpenModal).toHaveBeenCalledWith("add-listen");
  });

  it.each([
    ["Edit Item", "edit"],
    ["Replace Image", "image"],
    ["Merge Items", "merge"],
    ["Delete Item", "delete"],
  ] as const)("opens %s", async (buttonName, modal) => {
    const { onOpenModal } = renderActions("Album");

    await userEvent.setup().click(screen.getByRole("button", { name: buttonName }));

    expect(onOpenModal).toHaveBeenCalledWith(modal);
  });
});
