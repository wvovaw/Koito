import { ChevronLeft, ChevronRight } from "lucide-react";

import { MONTHS, isFutureMonth, isUnavailableMonth } from "../model/period";

interface Props {
  year: number;
  month?: number;
  paramsYear: number;
  showYearly: boolean;
  firstActivity?: Date;
  showTime: boolean;
  onPreviousYear: () => void;
  onNextYear: () => void;
  onSelectMonth: (month: number) => void;
  onSelectYear: (year: number) => void;
  onShowTimeChange: (checked: boolean) => void;
}

export function RewindPeriodControls({
  year,
  month,
  paramsYear,
  showYearly,
  firstActivity,
  showTime,
  onPreviousYear,
  onNextYear,
  onSelectMonth,
  onSelectYear,
  onShowTimeChange,
}: Props) {
  return (
    <div className="flex flex-col items-start gap-4">
      <div className="flex flex-col items-center gap-4 mt-4 sm:mt-14 w-[250px] mx-auto">
        {!showYearly && (
          <>
            <div className="flex items-center gap-6 justify-around">
              <button
                type="button"
                aria-label="Previous year"
                onClick={onPreviousYear}
                className="p-2 disabled:opacity-0"
                disabled={
                  new Date(year - 1, month || 0) > new Date() ||
                  (firstActivity && year - 1 < firstActivity.getFullYear())
                }
              >
                <ChevronLeft size={20} />
              </button>
              <p className="font-medium text-xl text-center w-30">{year}</p>
              <button
                type="button"
                aria-label="Next year"
                onClick={onNextYear}
                className="p-2 disabled:opacity-0"
                disabled={isFutureMonth(0, year + 1)}
              >
                <ChevronRight size={20} />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-2">
              {MONTHS.map((m, i) => {
                const isSelected = month !== undefined && i === month - 1 && paramsYear === year;
                const unavailable = isUnavailableMonth(i, year, firstActivity);
                return (
                  <button
                    key={m}
                    className={`px-12 py-2 rounded-(--border-radius)
                      ${isSelected ? "card" : "border-1 border-(--color-bg)"}
                      ${unavailable ? "color-fg-tertiary" : "hover:bg-(--color-bg-secondary)"}
                    `}
                    onClick={() => onSelectMonth(i + 1)}
                    disabled={unavailable || isSelected}
                  >
                    {m.substring(0, 3)}
                  </button>
                );
              })}
            </div>
          </>
        )}
        {showYearly && firstActivity && (
          <div className="grid grid-cols-2 gap-2">
            {Array.from(
              {
                length: new Date().getFullYear() - firstActivity.getFullYear(),
              },
              (_, index) => firstActivity.getFullYear() + index,
            ).map((y) => (
              <button
                key={y}
                className={`px-10 py-2 rounded-(--border-radius) hover:bg-(--color-bg-secondary)
                  ${y === year && !month ? "card" : "border-1 border-(--color-bg)"}
                `}
                onClick={() => onSelectYear(y)}
                disabled={(!month || month === 0) && y === year}
              >
                {y}
              </button>
            ))}
          </div>
        )}
        <div className="flex items-center gap-2">
          <input
            id="show-time-checkbox"
            type="checkbox"
            checked={showTime}
            onChange={(e) => onShowTimeChange(e.target.checked)}
          />
          <label htmlFor="show-time-checkbox">Show time listened?</label>
        </div>
      </div>
    </div>
  );
}
