import { afterEach, describe, expect, it, vi } from "vitest";

import { formatRewindTitle, isBeforeFirstActivity, isFutureMonth, isUnavailableMonth, parseParams } from "./period";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

afterEach(() => {
  vi.useRealTimers();
});

describe("parseParams", () => {
  it.each([
    { name: "June", now: new Date(2026, 5, 15, 12), expected: { month: 5, year: 2026 } },
    { name: "January", now: new Date(2026, 0, 15, 12), expected: { month: 0, year: 2025 } },
  ])("defaults to the previous month in $name", ({ now, expected }) => {
    fixDate(now);

    expect(parseParams(new URLSearchParams())).toEqual(expected);
  });

  it("parses explicit year and month", () => {
    expect(parseParams(new URLSearchParams("year=2025&month=3"))).toEqual({ year: 2025, month: 3 });
  });

  it("parses year without month", () => {
    expect(parseParams(new URLSearchParams("year=2025"))).toEqual({ year: 2025 });
  });

  it.each([
    { month: 1, expectedYear: 2026 },
    { month: 5, expectedYear: 2026 },
    { month: 6, expectedYear: 2026 },
    { month: 7, expectedYear: 2025 },
    { month: 12, expectedYear: 2025 },
  ])("infers year $expectedYear for month=$month without year", ({ month, expectedYear }) => {
    fixDate(new Date(2026, 5, 15, 12));

    expect(parseParams(new URLSearchParams(`month=${month}`))).toEqual({ year: expectedYear, month });
  });
});

describe("formatRewindTitle", () => {
  it("formats monthly and yearly titles", () => {
    expect(formatRewindTitle(2026, 5)).toBe("Your May 2026 Rewind");
    expect(formatRewindTitle(2025)).toMatch(/^Your\s+2025 Rewind$/);
  });
});

describe("rewind period availability", () => {
  it("marks future months and next years as future", () => {
    const now = new Date(2026, 5, 15, 12);

    expect(isFutureMonth(4, 2026, now)).toBe(false);
    expect(isFutureMonth(5, 2026, now)).toBe(true);
    expect(isFutureMonth(0, 2027, now)).toBe(true);
  });

  it("checks months against the first activity date", () => {
    const firstActivity = new Date(2024, 0, 1, 12);

    expect(isBeforeFirstActivity(0, 2024, firstActivity)).toBe(false);
    expect(isBeforeFirstActivity(11, 2023, firstActivity)).toBe(true);
    expect(isBeforeFirstActivity(0, 2020)).toBe(false);
  });

  it("combines future and first-activity limits", () => {
    const now = new Date(2026, 5, 15, 12);
    const firstActivity = new Date(2024, 0, 1, 12);

    expect(isUnavailableMonth(0, 2023, firstActivity, now)).toBe(true);
    expect(isUnavailableMonth(4, 2026, firstActivity, now)).toBe(false);
    expect(isUnavailableMonth(5, 2026, firstActivity, now)).toBe(true);
  });
});
