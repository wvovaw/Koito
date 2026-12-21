import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import PeriodSelector from "./PeriodSelector";

describe("PeriodSelector", () => {
  it("renders the periods, marks the current one and reports clicks", async () => {
    const setter = vi.fn();
    const { rerender } = render(<PeriodSelector current="day" setter={setter} />);

    expect(screen.getByRole("button", { name: "Day" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "Week" })).toHaveAttribute("aria-pressed", "false");
    expect(setter).not.toHaveBeenCalled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Month" }));
    expect(setter).toHaveBeenCalledWith("month");

    rerender(<PeriodSelector compact current="month" setter={setter} />);
    expect(screen.getByRole("button", { name: "Month" })).toHaveAttribute("aria-pressed", "true");
    await user.click(screen.getByRole("button", { name: "Year" }));
    expect(setter).toHaveBeenLastCalledWith("year");
  });
});
