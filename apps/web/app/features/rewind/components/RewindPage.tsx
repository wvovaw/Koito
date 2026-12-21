import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useLocation, useNavigate } from "react-router";

import { useAppContext } from "~/shared/providers/AppProvider";

import { rewindSummaryQueryOptions } from "../api/queries";
import { parseParams } from "../model/period";
import { RewindPeriodControls } from "./RewindPeriodControls";
import { RewindResults } from "./RewindResults";

export function RewindPage() {
  const location = useLocation();
  const navigate = useNavigate();
  const { firstActivity } = useAppContext();

  const { year: loadedYear, month: loadedMonth } = parseParams(new URLSearchParams(location.search));

  const { data: stats, isPending, isError, error } = useQuery(rewindSummaryQueryOptions(loadedYear, loadedMonth));

  const [year, setYear] = useState(loadedYear);
  const [month, setMonth] = useState(loadedMonth);
  const [showYearly, setShowYearly] = useState(!loadedMonth || loadedMonth === 0);
  const [showTime, setShowTime] = useState(false);

  const updateParams = (updates: Record<string, string | null>) => {
    const nextParams = new URLSearchParams(location.search);
    for (const [key, val] of Object.entries(updates)) {
      if (val !== null) {
        nextParams.set(key, val);
      } else {
        nextParams.delete(key);
      }
    }
    navigate(`/rewind?${nextParams.toString()}`, { replace: false });
  };

  const navigateMonth = (newMonth: number) => {
    setMonth(newMonth);
    updateParams({ year: year.toString(), month: newMonth.toString() });
  };

  const navigateYear = (direction: "prev" | "next") => {
    setYear(direction === "next" ? year + 1 : year - 1);
  };

  const selectYear = (selectedYear: number) => {
    setYear(selectedYear);
    setMonth(undefined);
    updateParams({ year: selectedYear.toString(), month: null });
  };

  const pgTitle = `${stats?.title ?? "Rewind"} - Koito`;

  return (
    <div className="w-full min-h-screen">
      <title>{pgTitle}</title>
      <meta property="og:title" content={pgTitle} />
      <meta name="description" content={pgTitle} />
      <div className="flex flex-col lg:flex-row items-center lg:items-start lg:mt-15 mt-5 gap-10 w-19/20 mx-auto px-5 md:px-10">
        <RewindPeriodControls
          year={year}
          month={month}
          paramsYear={loadedYear}
          showYearly={showYearly}
          firstActivity={firstActivity}
          showTime={showTime}
          onPreviousYear={() => navigateYear("prev")}
          onNextYear={() => navigateYear("next")}
          onSelectMonth={navigateMonth}
          onSelectYear={selectYear}
          onShowTimeChange={setShowTime}
        />
        <RewindResults
          stats={stats}
          isPending={isPending}
          isError={isError}
          errorMessage={error?.message ?? ""}
          showTime={showTime}
          showYearly={showYearly}
          onShowYearlyChange={setShowYearly}
        />
      </div>
    </div>
  );
}
