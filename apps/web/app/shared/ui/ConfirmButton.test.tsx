import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { ConfirmButton } from "./ConfirmButton";

describe("ConfirmButton", () => {
  it("requires a second click before invoking onClick", async () => {
    const onClick = vi.fn();
    const user = userEvent.setup();

    render(<ConfirmButton onClick={onClick}>Delete</ConfirmButton>);

    const button = screen.getByRole("button", { name: "Delete" });
    await user.click(button);

    expect(onClick).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Are you sure?" })).toBeInTheDocument();

    await user.click(button);

    expect(onClick).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Delete" })).toBeInTheDocument();
  });

  it("resets the confirmation after the timeout", () => {
    vi.useFakeTimers();
    try {
      const onClick = vi.fn();
      render(<ConfirmButton onClick={onClick}>Delete</ConfirmButton>);

      const button = screen.getByRole("button", { name: "Delete" });
      fireEvent.click(button);
      expect(screen.getByRole("button", { name: "Are you sure?" })).toBeInTheDocument();

      act(() => {
        vi.advanceTimersByTime(3000);
      });

      expect(screen.getByRole("button", { name: "Delete" })).toBeInTheDocument();
      fireEvent.click(screen.getByRole("button", { name: "Delete" }));
      expect(onClick).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });
});
