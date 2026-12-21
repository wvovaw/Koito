import { getRewindParams } from "~/shared/lib/utils";

export const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

export interface RewindPeriod {
  year: number;
  month?: number;
}

export const parseParams = (params: URLSearchParams): RewindPeriod => {
  const rawYear = params.get("year");
  const rawMonth = params.get("month");

  if (!rawYear && !rawMonth) return getRewindParams();
  if (rawYear && rawMonth) return { year: parseInt(rawYear), month: parseInt(rawMonth) };
  if (rawYear) return { year: parseInt(rawYear) };

  const month = parseInt(rawMonth!);
  const now = new Date();
  const currentYear = now.getFullYear();
  const currentMonth = now.getMonth() + 1;
  return { year: month <= currentMonth ? currentYear : currentYear - 1, month };
};

export function formatRewindTitle(year: number, month?: number): string {
  return `Your ${month && month > 0 ? MONTHS[month - 1] : ""} ${year} Rewind`;
}

// monthIndex is 0-indexed (array index), matching JS Date convention
export function isFutureMonth(monthIndex: number, year: number, now: Date): boolean {
  return new Date(year, monthIndex + 1) > now;
}

export function isBeforeFirstActivity(monthIndex: number, year: number, firstActivity?: Date): boolean {
  return !!firstActivity && new Date(year, monthIndex + 1) < firstActivity;
}

export function isUnavailableMonth(
  monthIndex: number,
  year: number,
  firstActivity: Date | undefined,
  now: Date,
): boolean {
  return isFutureMonth(monthIndex, year, now) || isBeforeFirstActivity(monthIndex, year, firstActivity);
}
