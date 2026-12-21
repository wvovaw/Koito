import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { renderWithRouter } from "../../../test/render";
import SidebarItem from "./SidebarItem";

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
});
