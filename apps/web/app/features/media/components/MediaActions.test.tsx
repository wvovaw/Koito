import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { renderWithProviders } from "../../../../test/render";
import { MediaActions } from "./MediaActions";

vi.mock("./MediaModals", () => ({
  MediaModals: ({ activeModal }: { activeModal: string | null }) => <div data-testid="active-modal">{activeModal}</div>,
}));

function renderActions(type: "Artist" | "Album" | "Track") {
  return renderWithProviders(
    <MediaActions
      type={type}
      title="Fixture"
      id={10}
      imgItemId={20}
      musicbrainzId={null}
      mergeFunc={vi.fn()}
      mergeCleanerFunc={(results) => results}
      iconSize={30}
    />,
  );
}

describe("MediaActions", () => {
  it("opens the add-listen modal from the track action", async () => {
    renderActions("Track");

    const user = userEvent.setup();
    expect(screen.queryByRole("button", { name: "Replace Image" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add Listen" }));

    expect(await screen.findByTestId("active-modal")).toHaveTextContent("add-listen");
  });

  it.each([
    ["Edit Item", "edit"],
    ["Replace Image", "image"],
    ["Merge Items", "merge"],
    ["Delete Item", "delete"],
  ] as const)("opens %s", async (buttonName, modal) => {
    renderActions("Album");

    await userEvent.setup().click(screen.getByRole("button", { name: buttonName }));

    expect(await screen.findByTestId("active-modal")).toHaveTextContent(modal);
  });
});
