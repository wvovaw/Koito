import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { RewindPeriodControls } from "./RewindPeriodControls";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

afterEach(() => {
  vi.useRealTimers();
});

function renderControls(overrides: Partial<React.ComponentProps<typeof RewindPeriodControls>> = {}) {
  const props: React.ComponentProps<typeof RewindPeriodControls> = {
    year: 2026,
    month: 5,
    paramsYear: 2026,
    showYearly: false,
    firstActivity: new Date(2024, 0, 1, 12),
    showTime: false,
    onPreviousYear: vi.fn(),
    onNextYear: vi.fn(),
    onSelectMonth: vi.fn(),
    onSelectYear: vi.fn(),
    onShowTimeChange: vi.fn(),
    ...overrides,
  };
  return { ...render(<RewindPeriodControls {...props} />), props };
}

describe("RewindPeriodControls", () => {
  it("disables unavailable months and notifies month/year navigation", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    const { props } = renderControls();

    expect(screen.getByRole("button", { name: "Apr" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "May" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Jun" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next year" })).toBeDisabled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Apr" }));
    expect(props.onSelectMonth).toHaveBeenCalledWith(4);

    await user.click(screen.getByRole("button", { name: "Previous year" }));
    expect(props.onPreviousYear).toHaveBeenCalledTimes(1);

    await user.click(screen.getByLabelText("Show time listened?"));
    expect(props.onShowTimeChange).toHaveBeenCalledWith(true);
  });

  it("lists selectable years in yearly mode", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    const { props } = renderControls({ showYearly: true, month: undefined });

    expect(screen.getByRole("button", { name: "2024" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "2025" })).toBeEnabled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "2025" }));
    expect(props.onSelectYear).toHaveBeenCalledWith(2025);
  });
});
