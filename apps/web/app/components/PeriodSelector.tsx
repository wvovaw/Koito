import { useEffect, useRef } from "react";

import { Card } from "~/shared/ui/Card";

interface Props {
  setter: (value: string) => void;
  current: string;
  disableCache?: boolean;
  compact?: boolean;
}

const periodDisplay = (str: string) => {
  return str.split("_").map((w) =>
    w
      .split("")
      .map((char, index) => (index === 0 ? char.toUpperCase() : char))
      .join(""),
  )[0];
};

export default function PeriodSelector({ setter, current, disableCache = false, compact = false }: Props) {
  const periods = ["day", "week", "month", "year", "all_time"];

  const setPeriod = (val: string) => {
    setter(val);
    if (!disableCache) {
      localStorage.setItem("period_selection_" + window.location.pathname.split("/")[1], val);
    }
  };

  const cacheLoaded = useRef(false);

  useEffect(() => {
    if (disableCache || cacheLoaded.current) return;
    cacheLoaded.current = true;
    const cached = localStorage.getItem("period_selection_" + window.location.pathname.split("/")[1]);
    if (cached) {
      setter(cached);
    }
  }, [disableCache, setter]);

  if (compact) {
    return (
      <div className="flex shrink-0 gap-2 sm:gap-3 text-[10px] sm:text-[11px]">
        {periods.map((p) => (
          <button
            key={`period_setter_${p}`}
            className={`uppercase period-selector compact inline-flex items-center min-h-6 ${
              p === current ? "underline" : ""
            }`}
            onClick={() => setPeriod(p)}
            aria-pressed={p === current}
          >
            {periodDisplay(p)}
          </button>
        ))}
      </div>
    );
  }

  return (
    <Card className="flex gap-2 grow-0 text-sm sm:text-[16px] px-3 sm:px-6 py-2">
      {periods.map((p, i) => (
        <div key={`period_setter_${p}`}>
          <button
            className={`uppercase period-selector inline-flex items-center min-h-6 ${
              p === current ? "text-fg underline font-semibold" : "text-fg-tertiary"
            } ${i !== periods.length - 1 ? "pr-8" : ""}`}
            onClick={() => setPeriod(p)}
            aria-pressed={p === current}
          >
            {periodDisplay(p)}
          </button>
        </div>
      ))}
    </Card>
  );
}
