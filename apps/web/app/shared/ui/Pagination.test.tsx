import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Pagination } from "./Pagination";

describe("Pagination", () => {
  it("renders Prev/Next buttons and disables them at the bounds", async () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    const user = userEvent.setup();

    const { rerender } = render(<Pagination page={2} hasNextPage onPrev={onPrev} onNext={onNext} />);

    expect(screen.getByRole("navigation", { name: "Pagination" })).toBeInTheDocument();
    const prev = screen.getByRole("button", { name: "Prev" });
    const next = screen.getByRole("button", { name: "Next" });
    expect(prev).toBeEnabled();
    expect(next).toBeEnabled();
    expect(prev).toHaveAttribute("type", "button");
    expect(next).toHaveAttribute("type", "button");

    await user.click(prev);
    await user.click(next);
    expect(onPrev).toHaveBeenCalledTimes(1);
    expect(onNext).toHaveBeenCalledTimes(1);

    rerender(<Pagination page={1} hasNextPage={false} onPrev={onPrev} onNext={onNext} />);
    expect(screen.getByRole("button", { name: "Prev" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Prev" }));
    await user.click(screen.getByRole("button", { name: "Next" }));
    expect(onPrev).toHaveBeenCalledTimes(1);
    expect(onNext).toHaveBeenCalledTimes(1);
  });

  it("enables only the available direction at each boundary and ignores disabled clicks", async () => {
    const onPrev = vi.fn();
    const onNext = vi.fn();
    const user = userEvent.setup();

    const { rerender } = render(<Pagination page={1} hasNextPage onPrev={onPrev} onNext={onNext} />);

    const prev = screen.getByRole("button", { name: "Prev" });
    const next = screen.getByRole("button", { name: "Next" });
    expect(prev).toBeDisabled();
    expect(next).toBeEnabled();

    await user.click(prev);
    await user.click(next);
    expect(onPrev).not.toHaveBeenCalled();
    expect(onNext).toHaveBeenCalledTimes(1);

    rerender(<Pagination page={3} hasNextPage={false} onPrev={onPrev} onNext={onNext} />);

    expect(prev).toBeEnabled();
    expect(next).toBeDisabled();

    await user.click(next);
    await user.click(prev);
    expect(onNext).toHaveBeenCalledTimes(1);
    expect(onPrev).toHaveBeenCalledTimes(1);
  });
});
