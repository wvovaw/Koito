import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import SidebarSearch from "./SidebarSearch";

vi.mock("~/features/search", () => ({
  SearchModal: ({ open, setOpen }: { open: boolean; setOpen: (open: boolean) => void }) => (
    <div data-testid="search-modal" data-open={String(open)}>
      <button type="button" onClick={() => setOpen(false)}>
        Mock close search
      </button>
    </div>
  ),
}));

function renderSearch() {
  return render(
    <>
      <input aria-label="Other input" />
      <textarea aria-label="Other textarea" />
      <div role="textbox" tabIndex={0} aria-label="Editable area" />
      <SidebarSearch size={18} />
    </>,
  );
}

describe("SidebarSearch", () => {
  it("opens from the button and toggles with the slash shortcut", async () => {
    renderSearch();
    const modal = screen.getByTestId("search-modal");
    expect(modal).toHaveAttribute("data-open", "false");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(modal).toHaveAttribute("data-open", "true");
    expect(screen.getByText("/")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Mock close search" }));
    expect(modal).toHaveAttribute("data-open", "false");

    fireEvent.keyDown(document, { key: "/" });
    expect(modal).toHaveAttribute("data-open", "true");

    fireEvent.keyDown(document, { key: "/" });
    expect(modal).toHaveAttribute("data-open", "false");
  });

  it("ignores the shortcut while typing in inputs, textareas, or editable areas", () => {
    renderSearch();
    const modal = screen.getByTestId("search-modal");

    const input = screen.getByLabelText("Other input");
    input.focus();
    fireEvent.keyDown(document, { key: "/" });
    expect(modal).toHaveAttribute("data-open", "false");

    const textarea = screen.getByLabelText("Other textarea");
    textarea.focus();
    fireEvent.keyDown(document, { key: "/" });
    expect(modal).toHaveAttribute("data-open", "false");

    const editable = screen.getByRole("textbox", { name: "Editable area" });
    Object.defineProperty(editable, "isContentEditable", { configurable: true, value: true });
    editable.focus();
    fireEvent.keyDown(document, { key: "/" });
    expect(modal).toHaveAttribute("data-open", "false");

    fireEvent.keyDown(document, { key: "a" });
    expect(modal).toHaveAttribute("data-open", "false");
  });

  it("removes the document key listener on unmount", () => {
    const removeListener = vi.spyOn(document, "removeEventListener");
    const { unmount, container } = renderSearch();
    const button = container.querySelector("button") as HTMLButtonElement;
    button.focus();

    unmount();

    expect(removeListener).toHaveBeenCalledWith("keydown", expect.any(Function));
  });
});
