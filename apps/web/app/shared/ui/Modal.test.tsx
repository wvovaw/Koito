import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { Modal } from "./Modal";

function ModalHarness() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open modal
      </button>
      <Modal isOpen={open} onClose={() => setOpen(false)} ariaLabel="Test modal">
        <button type="button">First action</button>
        <button type="button">Last action</button>
      </Modal>
    </>
  );
}

describe("Modal", () => {
  it("renders content in a portal when open and closes via the accessible close button", async () => {
    const onClose = vi.fn();
    const user = userEvent.setup();

    const { container } = render(
      <Modal isOpen onClose={onClose} ariaLabel="Example modal">
        <p>Modal content</p>
      </Modal>,
    );

    expect(screen.getByText("Modal content")).toBeInTheDocument();
    const dialog = screen.getByRole("dialog", { name: "Example modal" });
    expect(dialog).toHaveAttribute("aria-modal", "true");
    expect(container).not.toContainElement(dialog);
    expect(document.body).toContainElement(dialog);

    const closeButton = screen.getByRole("button", { name: "Close" });
    expect(closeButton).toHaveAttribute("type", "button");

    await user.click(closeButton);

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("does not render content when closed", () => {
    render(
      <Modal isOpen={false} onClose={vi.fn()}>
        <p>Hidden content</p>
      </Modal>,
    );

    expect(screen.queryByText("Hidden content")).not.toBeInTheDocument();
  });

  it("focuses the dialog, traps Tab, restores focus, and closes on Escape", async () => {
    const user = userEvent.setup();
    render(<ModalHarness />);

    const trigger = screen.getByRole("button", { name: "Open modal" });
    await user.click(trigger);

    const dialog = await screen.findByRole("dialog", { name: "Test modal" });
    const firstAction = screen.getByRole("button", { name: "First action" });
    const closeButton = screen.getByRole("button", { name: "Close" });
    expect(dialog.contains(document.activeElement)).toBe(true);
    expect(firstAction).toHaveFocus();

    closeButton.focus();
    await user.tab();
    expect(firstAction).toHaveFocus();

    await user.tab({ shift: true });
    expect(closeButton).toHaveFocus();

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Test modal" })).not.toBeInTheDocument());
    expect(trigger).toHaveFocus();
  });

  it("closes on outside mousedown but not when clicking inside the dialog", () => {
    const onClose = vi.fn();

    render(
      <>
        <Modal isOpen onClose={onClose} ariaLabel="Outside click modal">
          <button type="button">Inside</button>
        </Modal>
        <div data-modal-layer data-testid="modal-layer" />
      </>,
    );

    fireEvent.mouseDown(screen.getByRole("button", { name: "Inside" }));
    expect(onClose).not.toHaveBeenCalled();

    fireEvent.mouseDown(screen.getByTestId("modal-layer"));
    expect(onClose).not.toHaveBeenCalled();

    fireEvent.mouseDown(document.body);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("moves focus into the trap when the dialog itself is focused and supports top alignment sizing", async () => {
    const user = userEvent.setup();
    render(
      <Modal isOpen onClose={vi.fn()} ariaLabel="Sized modal" align="top" maxW={420} h={320}>
        <button type="button">First action</button>
        <button type="button">Last action</button>
      </Modal>,
    );

    const dialog = screen.getByRole("dialog", { name: "Sized modal" });
    expect(dialog).toHaveStyle({ maxWidth: "420px", height: "320px" });
    expect(dialog.parentElement).toHaveClass("items-start");

    const firstAction = screen.getByRole("button", { name: "First action" });
    dialog.focus();
    expect(dialog).toHaveFocus();

    await user.tab();
    expect(firstAction).toHaveFocus();

    dialog.focus();
    await user.tab({ shift: true });
    expect(screen.getByRole("button", { name: "Close" })).toHaveFocus();
  });
});
