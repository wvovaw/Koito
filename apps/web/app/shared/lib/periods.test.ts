import { describe, expect, it } from "vitest";

import { getDateRange, getMonthOptions, getWeekOptions, getYearLowerLimit, getYearOptions } from "./periods";

const LOCALE = "en-US";
const NOW = new Date(2026, 5, 15, 12, 30, 45, 500);

describe("getYearLowerLimit", () => {
  it("uses the first activity year when it is available", () => {
    const now = new Date(NOW);
    const before = now.getTime();

    expect(getYearLowerLimit(new Date(2024, 0, 1), now)).toBe(2024);
    expect(now.getTime()).toBe(before);
  });

  it("returns a year number ten years before now without first activity", () => {
    const now = new Date(2026, 5, 15);
    const before = now.getTime();

    const result = getYearLowerLimit(undefined, now);

    expect(result).toBe(2016);
    expect(typeof result).toBe("number");
    expect(result).toBeLessThan(10000);
    expect(now.getTime()).toBe(before);
  });
});

describe("getYearOptions", () => {
  it("lists years from now down to the first activity year", () => {
    const now = new Date(NOW);
    const before = now.getTime();

    expect(getYearOptions(now, new Date(2024, 0, 1))).toEqual(["2026", "2025", "2024"]);
    expect(now.getTime()).toBe(before);
  });

  it("lists the last ten years when first activity is unknown", () => {
    const now = new Date(NOW);
    const before = now.getTime();

    expect(getYearOptions(now)).toEqual([
      "2026",
      "2025",
      "2024",
      "2023",
      "2022",
      "2021",
      "2020",
      "2019",
      "2018",
      "2017",
      "2016",
    ]);
    expect(now.getTime()).toBe(before);
  });
});

describe("getMonthOptions", () => {
  it("returns string months from 1 to 12", () => {
    expect(getMonthOptions()).toEqual(Array.from({ length: 12 }, (_, i) => `${i + 1}`));
  });
});

describe("getWeekOptions", () => {
  it("returns string weeks from 1 to 53", () => {
    expect(getWeekOptions()).toEqual(Array.from({ length: 53 }, (_, i) => `${i + 1}`));
  });
});

describe("getDateRange", () => {
  const cases = [
    {
      name: "day",
      params: { period: "day" },
      now: NOW,
      expected: "June 15, 2026 – June 15, 2026",
    },
    {
      name: "week",
      params: { period: "week" },
      now: NOW,
      expected: "June 9, 2026 – June 15, 2026",
    },
    {
      name: "month",
      params: { period: "month" },
      now: NOW,
      expected: "May 15, 2026 – June 15, 2026",
    },
    {
      name: "month in January",
      params: { period: "month" },
      now: new Date(2026, 0, 10, 12, 30),
      expected: "December 10, 2025 – January 10, 2026",
    },
    {
      name: "year",
      params: { period: "year" },
      now: NOW,
      expected: "June 15, 2025 – June 15, 2026",
    },
    {
      name: "all_time",
      params: { period: "all_time" },
      now: NOW,
      expected: "All Time",
    },
    {
      name: "default period",
      params: { period: "unknown" },
      now: NOW,
      expected: "",
    },
    {
      name: "selected year",
      params: { period: "day", year: "2024" },
      now: NOW,
      expected: "January 1, 2024 – December 31, 2024",
    },
    {
      name: "selected leap February",
      params: { period: "day", year: "2024", month: "2" },
      now: NOW,
      expected: "February 1, 2024 – February 29, 2024",
    },
    {
      name: "selected non-leap February",
      params: { period: "day", year: "2023", month: "2" },
      now: NOW,
      expected: "February 1, 2023 – February 28, 2023",
    },
    {
      name: "selected week",
      params: { period: "day", year: "2024", week: "10" },
      now: NOW,
      expected: "March 4, 2024 – March 10, 2024",
    },
    {
      name: "selected first week",
      params: { period: "day", year: "2025", week: "1" },
      now: NOW,
      expected: "January 1, 2025 – January 7, 2025",
    },
    {
      name: "selected week crossing into the next year",
      params: { period: "day", year: "2024", week: "53" },
      now: NOW,
      expected: "December 30, 2024 – January 5, 2025",
    },
    {
      name: "selected month taking precedence over a week",
      params: { period: "day", year: "2024", month: "2", week: "10" },
      now: NOW,
      expected: "February 1, 2024 – February 29, 2024",
    },
  ];

  it.each(cases)("formats $name without mutating now", ({ params, now, expected }) => {
    const nowCopy = new Date(now);
    const before = nowCopy.getTime();

    expect(getDateRange(params, nowCopy, LOCALE)).toBe(expected);
    expect(nowCopy.getTime()).toBe(before);
  });
});
