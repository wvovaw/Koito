import { afterEach, describe, expect, it, vi } from "vitest";

import { formatPlays, getRewindParams, timeListenedString, timeSince } from "./utils";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

afterEach(() => {
  vi.useRealTimers();
});

describe("timeSince", () => {
  const now = new Date(2026, 5, 15, 12, 0, 0);

  it.each([
    { name: "just now", seconds: 0, expected: "just now" },
    { name: "a future timestamp", seconds: -30, expected: "just now" },
    { name: "one second", seconds: 1, expected: "1 second ago" },
    { name: "seconds", seconds: 30, expected: "30 seconds ago" },
    { name: "one minute", seconds: 60, expected: "1 minute ago" },
    { name: "minutes", seconds: 120, expected: "2 minutes ago" },
    { name: "one hour", seconds: 3600, expected: "1 hour ago" },
    { name: "hours", seconds: 7200, expected: "2 hours ago" },
    { name: "one day", seconds: 86400, expected: "1 day ago" },
  ])("formats $name", ({ seconds, expected }) => {
    fixDate(now);

    expect(timeSince(new Date(now.getTime() - seconds * 1000))).toBe(expected);
  });

  it("formats dates older than one day with a localized date and time", () => {
    fixDate(now);
    const old = new Date(now.getTime() - 86401 * 1000);
    const dateString = old.toLocaleDateString([], { month: "numeric", year: "2-digit", day: "numeric" });
    const timeString = old.toLocaleTimeString([], { timeStyle: "short" });

    const result = timeSince(old);

    expect(result).toBe(`${dateString} ${timeString}`);
    expect(result).not.toContain("ago");
  });
});

describe("timeListenedString", () => {
  it.each([
    { seconds: 0, expected: "" },
    { seconds: 59, expected: "0 minutes listened" },
    { seconds: 60, expected: "1 minutes listened" },
    { seconds: 3599, expected: "59 minutes listened" },
    { seconds: 3600, expected: "60 minutes listened" },
  ])("formats $seconds seconds", ({ seconds, expected }) => {
    expect(timeListenedString(seconds)).toBe(expected);
  });
});

describe("formatPlays", () => {
  it.each([
    { plays: 0, expected: "0 plays" },
    { plays: 1, expected: "1 play" },
    { plays: 2, expected: "2 plays" },
  ])("formats $plays plays", ({ plays, expected }) => {
    expect(formatPlays(plays)).toBe(expected);
  });
});

describe("getRewindParams", () => {
  it.each([
    { name: "January", now: new Date(2026, 0, 15, 12), expected: { month: 0, year: 2025 } },
    { name: "June", now: new Date(2026, 5, 15, 12), expected: { month: 5, year: 2026 } },
    { name: "December", now: new Date(2026, 11, 15, 12), expected: { month: 11, year: 2026 } },
  ])("returns the previous month in $name", ({ now, expected }) => {
    fixDate(now);

    expect(getRewindParams()).toEqual(expected);
  });
});
