import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import SidebarSettings from "./SidebarSettings";

vi.mock("~/features/settings", () => ({
  SettingsModal: ({ open, setOpen }: { open: boolean; setOpen: (open: boolean) => void }) => (
    <div data-testid="settings-modal" data-open={String(open)}>
      <button type="button" onClick={() => setOpen(false)}>
        Mock close settings
      </button>
    </div>
  ),
}));

vi.mock("~/shared/providers/AppProvider", () => ({
  useAppContext: () => ({ updateAvailable: true }),
}));

function renderSettings() {
  return render(
    <>
      <input aria-label="Other input" />
      <textarea aria-label="Other textarea" />
      <SidebarSettings size={18} />
    </>,
  );
}

describe("SidebarSettings", () => {
  it("opens from the button and toggles with the backslash shortcut", async () => {
    const { container } = renderSettings();
    const modal = screen.getByTestId("settings-modal");
    expect(modal).toHaveAttribute("data-open", "false");

    const settingsButton = screen.getByRole("button", { name: "Settings" });
    expect(settingsButton.querySelector(".bg-info")).not.toBeNull();

    const user = userEvent.setup();
    await user.click(settingsButton);
    expect(modal).toHaveAttribute("data-open", "true");

    await user.click(screen.getByRole("button", { name: "Mock close settings" }));
    expect(modal).toHaveAttribute("data-open", "false");

    fireEvent.keyDown(document, { key: "\\" });
    expect(modal).toHaveAttribute("data-open", "true");

    fireEvent.keyDown(document, { key: "\\" });
    expect(modal).toHaveAttribute("data-open", "false");
    expect(container.querySelector("kbd")).toHaveTextContent("\\");
  });

  it("ignores the shortcut while typing and removes its listener on unmount", () => {
    const removeListener = vi.spyOn(document, "removeEventListener");
    const { unmount } = renderSettings();
    const modal = screen.getByTestId("settings-modal");

    screen.getByLabelText("Other input").focus();
    fireEvent.keyDown(document, { key: "\\" });
    expect(modal).toHaveAttribute("data-open", "false");

    screen.getByLabelText("Other textarea").focus();
    fireEvent.keyDown(document, { key: "\\" });
    expect(modal).toHaveAttribute("data-open", "false");

    fireEvent.keyDown(document, { key: "x" });
    expect(modal).toHaveAttribute("data-open", "false");

    unmount();
    expect(removeListener).toHaveBeenCalledWith("keydown", expect.any(Function));
  });
});
