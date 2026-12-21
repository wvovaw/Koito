import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Button } from "./Button";

describe("Button", () => {
  it("uses type=button by default, applies variants, and forwards clicks", async () => {
    const onClick = vi.fn();
    const user = userEvent.setup();

    const { rerender } = render(<Button onClick={onClick}>Save</Button>);

    const button = screen.getByRole("button", { name: "Save" });
    expect(button).toHaveAttribute("type", "button");
    expect(button).toHaveClass("large-button");
    await user.click(button);
    expect(onClick).toHaveBeenCalledTimes(1);

    rerender(<Button variant="danger">Delete</Button>);
    expect(screen.getByRole("button", { name: "Delete" })).toHaveClass("large-button", "danger");

    rerender(<Button variant="default">Prev</Button>);
    const defaultButton = screen.getByRole("button", { name: "Prev" });
    expect(defaultButton).toHaveClass("default");
    expect(defaultButton).not.toHaveClass("large-button");
  });

  it("does not call onClick when disabled", async () => {
    const onClick = vi.fn();
    const user = userEvent.setup();

    render(
      <Button onClick={onClick} disabled>
        Disabled
      </Button>,
    );

    const button = screen.getByRole("button", { name: "Disabled" });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(onClick).not.toHaveBeenCalled();
  });
});
