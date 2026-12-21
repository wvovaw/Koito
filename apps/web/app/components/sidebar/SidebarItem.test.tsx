import { act, fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { renderWithRouter } from "../../../test/render";
import SidebarItem from "./SidebarItem";

afterEach(() => {
  vi.useRealTimers();
});

describe("SidebarItem", () => {
  it("renders an external navigation link with a text shortcut and modal", () => {
    renderWithRouter(() => (
      <SidebarItem
        name="World map"
        to="/world-map"
        externalLink
        keyHint="W"
        onClick={vi.fn()}
        modal={<span>Modal content</span>}
      >
        <span>Icon</span>
      </SidebarItem>
    ));

    const link = screen.getByRole("link", { name: "World map" });
    expect(link).toHaveAttribute("href", "/world-map");
    expect(link).toHaveAttribute("target", "_blank");
    expect(screen.getByText("W")).toBeInTheDocument();
    expect(screen.getByText("W").tagName).toBe("KBD");
    expect(screen.getByText("Modal content")).toBeInTheDocument();
  });

  it("renders a button with an icon shortcut and forwards clicks", async () => {
    const onClick = vi.fn();
    const user = userEvent.setup();
    renderWithRouter(() => (
      <SidebarItem name="Settings" keyHint={<svg data-testid="shortcut-icon" />} icon onClick={onClick} modal={null}>
        <span>Icon</span>
      </SidebarItem>
    ));

    const button = screen.getByRole("button", { name: "Settings" });
    expect(button).toHaveAttribute("type", "button");
    expect(screen.getByTestId("shortcut-icon")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Settings" })).not.toBeInTheDocument();

    await user.click(button);
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("runs onIntent after a short hover or focus and cancels on leave or blur", () => {
    vi.useFakeTimers();
    const onIntent = vi.fn();
    renderWithRouter(() => (
      <SidebarItem name="Intent" onClick={vi.fn()} onIntent={onIntent} modal={null}>
        <span>Icon</span>
      </SidebarItem>
    ));
    const button = screen.getByRole("button", { name: "Intent" });

    fireEvent.mouseEnter(button);
    act(() => vi.advanceTimersByTime(99));
    expect(onIntent).not.toHaveBeenCalled();
    act(() => vi.advanceTimersByTime(1));
    expect(onIntent).toHaveBeenCalledTimes(1);

    fireEvent.mouseEnter(button);
    fireEvent.mouseLeave(button);
    act(() => vi.advanceTimersByTime(200));
    expect(onIntent).toHaveBeenCalledTimes(1);

    fireEvent.focus(button);
    fireEvent.blur(button);
    act(() => vi.advanceTimersByTime(200));
    expect(onIntent).toHaveBeenCalledTimes(1);
  });
});
