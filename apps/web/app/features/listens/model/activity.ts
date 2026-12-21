import type { ListenActivityItem } from "~/shared/api/client";

import { formatPlays } from "~/shared/lib/utils";

export const ACTIVITY_WEEKS = 36;
export const ACTIVITY_COMPACT_WIDTH = 480;
export const ACTIVITY_HIDDEN_COMPACT_WEEKS = 10;

export interface ActivityCell {
  date: Date;
  listens: number;
  isFuture: boolean;
}

export interface ActivityMonthLabel {
  col: number;
  label: string;
}

export function getBlendAmount(v: number, t: number): number {
  if (t <= 0) return 0.1;
  v = Math.min(v, t);
  return 0.1 + (v / t) * 0.9;
}

function dateKey(date: Date): string {
  return `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
}

export function getActivityFirstDay(language: string): number {
  try {
    // This doesn't work in Firefox
    // https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Intl/Locale/getWeekInfo
    return new Intl.Locale(language).getWeekInfo().firstDay;
  } catch {
    // Fall back to Monday when getWeekInfo is unavailable.
    return 1;
  }
}

export function buildActivityCells(
  activity: readonly ListenActivityItem[],
  now: Date,
  firstDay: number,
  weeks = ACTIVITY_WEEKS,
): ActivityCell[] {
  const listenMap = new Map<string, number>();
  for (const item of activity) {
    listenMap.set(dateKey(new Date(item.start_time)), item.listens);
  }

  // Align the grid to calendar weeks (Monday = row 0, Sunday = row 6).
  // Column 0 is the oldest week; the last column is the current (partial) week.
  const today = new Date(now);
  today.setHours(0, 0, 0, 0);
  const daysSinceFirstDay = (today.getDay() + (7 - firstDay)) % 7;
  const gridStart = new Date(today);
  gridStart.setDate(gridStart.getDate() - daysSinceFirstDay - (weeks - 1) * 7);

  const allCells: ActivityCell[] = [];
  for (let col = 0; col < weeks; col++) {
    for (let row = 0; row < 7; row++) {
      const date = new Date(gridStart);
      date.setDate(date.getDate() + col * 7 + row);
      const isFuture = date > today;
      allCells.push({ date, listens: listenMap.get(dateKey(date)) ?? 0, isFuture });
    }
  }
  return allCells;
}

export function getVisibleActivityCells(cells: ActivityCell[], containerWidth: number): ActivityCell[] {
  const isCompact = containerWidth > 0 && containerWidth < ACTIVITY_COMPACT_WIDTH;
  // remove 10 oldest weeks so cells stay readable in narrow containers
  return isCompact ? cells.slice(ACTIVITY_HIDDEN_COMPACT_WEEKS * 7) : cells;
}

export function getActivitySummary(cells: readonly ActivityCell[]): string {
  const weeksCount = cells.length / 7;
  const daysWithListens = cells.filter((c) => c.listens > 0).length;
  const totalPlays = cells.reduce((sum, c) => sum + c.listens, 0);
  let busiest = cells[0];
  for (const c of cells) {
    if (c.listens > busiest.listens) busiest = c;
  }
  if (!busiest || busiest.listens === 0) {
    return `No listens in the last ${weeksCount} weeks. Use arrow keys to explore days.`;
  }
  return `${daysWithListens} ${daysWithListens === 1 ? "day" : "days"} with listens, ${totalPlays} total plays. Busiest day: ${busiest.date.toLocaleDateString()} with ${formatPlays(busiest.listens)}. Use arrow keys to explore days.`;
}

export function getMonthLabels(cells: readonly ActivityCell[], containerWidth: number): ActivityMonthLabel[] {
  const weeksCount = cells.length / 7;
  const gridWidth = Math.max(0, containerWidth - (containerWidth >= 640 ? 56 : 32));
  const dayColWidth = containerWidth >= 640 ? 24 : 20;
  const colPitch = weeksCount > 0 ? (gridWidth - dayColWidth) / weeksCount : 0;
  let lastLabelCol = -1;
  let prevMonth = -1;
  const monthLabels: ActivityMonthLabel[] = [];
  for (let col = 0; col < weeksCount; col++) {
    const date = cells[col * 7].date;
    if (date.getMonth() === prevMonth) continue;
    prevMonth = date.getMonth();
    const label = date.toLocaleDateString(undefined, { month: "short" });
    const needed = label.length * 6.5 + 6;
    if (lastLabelCol === -1 || (col - lastLabelCol) * colPitch >= needed) {
      monthLabels.push({ col, label });
      lastLabelCol = col;
    }
  }
  return monthLabels;
}
