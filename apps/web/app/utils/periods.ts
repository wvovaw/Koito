export interface DateRangeParams {
  period: string;
  year?: string | null;
  month?: string | null;
  week?: string | null;
}

export function getYearLowerLimit(firstActivity: Date | undefined, now: Date): number {
  return firstActivity ? firstActivity.getFullYear() : now.getFullYear() - 10;
}

export function getYearOptions(now: Date, firstActivity?: Date): string[] {
  const currentYear = now.getFullYear();
  const yearLowerLimit = getYearLowerLimit(firstActivity, now);
  return Array.from({ length: currentYear - yearLowerLimit + 1 }, (_, i) => `${currentYear - i}`);
}

export function getMonthOptions(): string[] {
  return Array.from({ length: 12 }, (_, i) => `${i + 1}`);
}

export function getWeekOptions(): string[] {
  return Array.from({ length: 53 }, (_, i) => `${i + 1}`);
}

export function getDateRange(params: DateRangeParams, now: Date, locale?: string): string {
  const { period, year, month, week } = params;

  let from: Date;
  let to: Date;

  const currentYear = now.getFullYear();
  const currentMonth = now.getMonth();
  const currentDate = now.getDate();

  if (year && month) {
    const yearNumber = parseInt(year, 10);
    const monthNumber = parseInt(month, 10);
    from = new Date(yearNumber, monthNumber - 1, 1);
    to = new Date(yearNumber, monthNumber, 0);
  } else if (year && week) {
    const yearNumber = parseInt(year, 10);
    const weekNumber = parseInt(week, 10);
    const startDay = 1 + (weekNumber - 1) * 7;
    from = new Date(yearNumber, 0, startDay);
    to = new Date(yearNumber, 0, startDay + 6);
  } else if (year) {
    const yearNumber = parseInt(year, 10);
    from = new Date(yearNumber, 0, 1);
    to = new Date(yearNumber, 11, 31);
  } else {
    switch (period) {
      case "day":
        from = new Date(now);
        to = new Date(now);
        break;
      case "week":
        to = new Date(now);
        from = new Date(currentYear, currentMonth, currentDate - 6);
        break;
      case "month":
        to = new Date(now);
        from =
          currentMonth === 0
            ? new Date(currentYear - 1, 11, currentDate)
            : new Date(currentYear, currentMonth - 1, currentDate);
        break;
      case "year":
        to = new Date(now);
        from = new Date(currentYear - 1, currentMonth, currentDate);
        break;
      case "all_time":
        return "All Time";
      default:
        return "";
    }
  }

  const formatter = new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "long",
    day: "numeric",
  });

  return `${formatter.format(from)} – ${formatter.format(to)}`;
}
