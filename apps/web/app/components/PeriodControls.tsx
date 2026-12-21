import { useState } from "react";
import { useLocation, useNavigate } from "react-router";

import type { Period } from "~/shared/api/client";

import { getDateRange, getMonthOptions, getWeekOptions, getYearOptions } from "~/shared/lib/periods";
import { useAppContext } from "~/shared/providers/AppProvider";

import PeriodSelector from "./PeriodSelector";

interface Props {
  defaultPeriod: string;
  resetParams?: string[];
}

const NO_RESET_PARAMS: string[] = [];

export default function PeriodControls({ defaultPeriod, resetParams = NO_RESET_PARAMS }: Props) {
  const location = useLocation();
  const navigate = useNavigate();

  const { firstActivity } = useAppContext();

  const [now] = useState(() => new Date());

  const currentParams = new URLSearchParams(location.search);

  const period = currentParams.get("period") ?? defaultPeriod;
  const year = currentParams.get("year");
  const month = currentParams.get("month");
  const week = currentParams.get("week");

  const updateParams = (params: Record<string, string | null>) => {
    const nextParams = new URLSearchParams(location.search);

    for (const key of resetParams) {
      nextParams.delete(key);
    }

    for (const key in params) {
      const val = params[key];
      if (val !== null) {
        nextParams.set(key, val);
      } else {
        nextParams.delete(key);
      }
    }

    const url = `${location.pathname}?${nextParams.toString()}`;
    navigate(url, { replace: false });
  };

  const handleSetPeriod = (p: Period) => {
    updateParams({
      period: p,
      page: "1",
      year: null,
      month: null,
      week: null,
    });
  };
  const handleSetYear = (val: string) => {
    if (val == "") {
      updateParams({
        period: period,
        page: "1",
        year: null,
        month: null,
        week: null,
      });
      return;
    }
    updateParams({
      period: null,
      page: "1",
      year: val,
    });
  };
  const handleSetMonth = (val: string) => {
    updateParams({
      period: null,
      page: "1",
      year: year ?? now.getFullYear().toString(),
      month: val,
    });
  };
  const handleSetWeek = (val: string) => {
    updateParams({
      period: null,
      page: "1",
      year: year ?? now.getFullYear().toString(),
      month: null,
      week: val,
    });
  };

  const yearOptions = getYearOptions(now, firstActivity);
  const monthOptions = getMonthOptions();
  const weekOptions = getWeekOptions();
  const dateRange = getDateRange({ period, year, month, week }, now);

  return (
    <>
      <div className="flex flex-col items-start lg:flex-row sm:items-start gap-2 sm:gap-4">
        <PeriodSelector current={period} setter={handleSetPeriod} />
        <div className="flex gap-3">
          <select
            aria-label="Year"
            value={year ?? ""}
            onChange={(e) => handleSetYear(e.target.value)}
            className="px-2 py-1 rounded border border-border"
          >
            <option value="">Year</option>
            {yearOptions.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
          <select
            aria-label="Month"
            value={month ?? ""}
            onChange={(e) => handleSetMonth(e.target.value)}
            className="px-2 py-1 rounded border border-border"
          >
            <option value="">Month</option>
            {monthOptions.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
          <select
            aria-label="Week"
            value={week ?? ""}
            onChange={(e) => handleSetWeek(e.target.value)}
            className="px-2 py-1 rounded border border-border"
          >
            <option value="">Week</option>
            {weekOptions.map((w) => (
              <option key={w} value={w}>
                {w}
              </option>
            ))}
          </select>
        </div>
      </div>
      <p className="mt-2 text-sm text-fg-secondary">{dateRange}</p>
    </>
  );
}
