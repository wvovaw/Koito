import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import PeriodSelector from "./PeriodSelector";

describe("PeriodSelector", () => {
  it("applies the cached period once and persists selections", async () => {
    const cacheKey = `period_selection_${window.location.pathname.split("/")[1]}`;
    localStorage.setItem(cacheKey, "week");
    const setter = vi.fn();
    const { rerender } = render(<PeriodSelector current="day" setter={setter} />);

    expect(setter).toHaveBeenCalledTimes(1);
    expect(setter).toHaveBeenCalledWith("week");

    const nextSetter = vi.fn();
    rerender(<PeriodSelector current="week" setter={nextSetter} />);
    expect(nextSetter).not.toHaveBeenCalled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Month" }));
    expect(nextSetter).toHaveBeenCalledWith("month");
    expect(localStorage.getItem(cacheKey)).toBe("month");
  });

  it("ignores the cache and skips writes when caching is disabled", async () => {
    const cacheKey = `period_selection_${window.location.pathname.split("/")[1]}`;
    localStorage.setItem(cacheKey, "week");
    const setter = vi.fn();
    const user = userEvent.setup();
    render(<PeriodSelector current="day" setter={setter} disableCache />);

    expect(setter).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Year" }));
    expect(setter).toHaveBeenCalledWith("year");
    expect(localStorage.getItem(cacheKey)).toBe("week");
  });
});
