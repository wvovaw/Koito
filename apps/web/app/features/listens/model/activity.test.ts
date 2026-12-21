import { describe, expect, it } from "vitest";

import {
  ACTIVITY_COMPACT_WIDTH,
  ACTIVITY_HIDDEN_COMPACT_WEEKS,
  ACTIVITY_WEEKS,
  buildActivityCells,
  getActivityFirstDay,
  getActivitySummary,
  getBlendAmount,
  getMonthLabels,
  getVisibleActivityCells,
} from "./activity";

const NOW = new Date(2026, 11, 21, 12, 30);
const ACTIVITY = [
  { start_time: new Date(2026, 11, 21, 9).toISOString(), listens: 4 },
  { start_time: new Date(2026, 11, 14, 9).toISOString(), listens: 2 },
];

describe("activity model", () => {
  it("computes clamped blend amounts", () => {
    expect(getBlendAmount(0, 0)).toBe(0.1);
    expect(getBlendAmount(5, 10)).toBe(0.55);
    expect(getBlendAmount(20, 10)).toBe(1);
  });

  it("falls back to Monday for an invalid locale", () => {
    expect(getActivityFirstDay("not a valid locale")).toBe(1);
  });

  it("builds a 36-week grid aligned to the first weekday and maps listens", () => {
    const cells = buildActivityCells(ACTIVITY, NOW, 1);

    expect(cells).toHaveLength(ACTIVITY_WEEKS * 7);
    const firstDate = cells[0].date;
    expect(firstDate.getDay()).toBe(1);
    expect(cells.filter((cell) => cell.isFuture)).toHaveLength(6);

    const todayCell = cells.find(
      (cell) => cell.date.getFullYear() === 2026 && cell.date.getMonth() === 11 && cell.date.getDate() === 21,
    );
    const weekAgoCell = cells.find(
      (cell) => cell.date.getFullYear() === 2026 && cell.date.getMonth() === 11 && cell.date.getDate() === 14,
    );
    expect(todayCell?.listens).toBe(4);
    expect(todayCell?.isFuture).toBe(false);
    expect(weekAgoCell?.listens).toBe(2);
  });

  it("aligns the grid to Sunday when the locale starts weeks on Sunday", () => {
    const cells = buildActivityCells([], NOW, 7, 1);

    expect(cells).toHaveLength(7);
    expect(cells[0].date.getDay()).toBe(0);
    expect(cells[0].date.getDate()).toBe(20);
  });

  it("hides the 10 oldest weeks only in compact containers", () => {
    const cells = buildActivityCells([], NOW, 1);
    const full = getVisibleActivityCells(cells, ACTIVITY_COMPACT_WIDTH);
    const compact = getVisibleActivityCells(cells, ACTIVITY_COMPACT_WIDTH - 1);

    expect(full).toHaveLength(ACTIVITY_WEEKS * 7);
    expect(full[0]).toBe(cells[0]);
    expect(compact).toHaveLength(ACTIVITY_WEEKS * 7 - ACTIVITY_HIDDEN_COMPACT_WEEKS * 7);
    expect(compact[0]).toBe(cells[ACTIVITY_HIDDEN_COMPACT_WEEKS * 7]);
  });

  it("summarizes empty and populated grids", () => {
    const emptyCells = buildActivityCells([], NOW, 1, 2);
    expect(getActivitySummary(emptyCells)).toBe("No listens in the last 2 weeks. Use arrow keys to explore days.");

    const cells = buildActivityCells(ACTIVITY, NOW, 1, 2);
    const summary = getActivitySummary(cells);
    expect(summary).toContain("2 days with listens, 6 total plays.");
    expect(summary).toContain("with 4 plays.");
  });

  it("places month labels at month transitions", () => {
    const cells = buildActivityCells([], NOW, 1);
    const labels = getMonthLabels(cells, 800);

    expect(labels.length).toBeGreaterThan(0);
    expect(labels[0].col).toBe(0);
    expect(new Set(labels.map((label) => label.col)).size).toBe(labels.length);
  });
});
