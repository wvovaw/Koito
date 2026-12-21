import type { RewindStats } from "~/shared/api/client";

import Rewind from "./Rewind";

interface Props {
  stats?: RewindStats;
  isPending: boolean;
  isError: boolean;
  errorMessage: string;
  showTime: boolean;
  showYearly: boolean;
  onShowYearlyChange: (showYearly: boolean) => void;
}

export function RewindResults({
  stats,
  isPending,
  isError,
  errorMessage,
  showTime,
  showYearly,
  onShowYearlyChange,
}: Props) {
  return (
    <div className="flex flex-col items-center gap-4">
      <div className="flex justify-around w-2/3 mb-4">
        <button className="period-selector" onClick={() => onShowYearlyChange(false)} aria-pressed={!showYearly}>
          MONTHLY
        </button>
        <button className="period-selector" onClick={() => onShowYearlyChange(true)} aria-pressed={showYearly}>
          YEARLY
        </button>
      </div>
      {isPending && <p>Loading...</p>}
      {isError && <p className="text-error">Failed to load summary: {errorMessage}</p>}
      {stats && <Rewind stats={stats} includeTime={showTime} />}
    </div>
  );
}
