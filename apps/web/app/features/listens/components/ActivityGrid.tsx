import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";

import { formatPlays } from "~/shared/lib/utils";
import CardHeader from "~/shared/ui/CardHeader";

import type { ListenActivityQuery } from "../api/keys";

import { listenActivityQueryOptions } from "../api/queries";
import {
  ACTIVITY_COMPACT_WIDTH,
  ACTIVITY_WEEKS,
  buildActivityCells,
  getActivityFirstDay,
  getActivitySummary,
  getBlendAmount,
  getMonthLabels,
  getVisibleActivityCells,
} from "../model/activity";

interface Props {
  month?: number;
  year?: number;
  artistId?: number;
  albumId?: number;
  trackId?: number;
}

const header = "Activity";

const MON_FIRST_DAYS = [
  { key: "mon", label: "Mon" },
  { key: "tue", label: "" },
  { key: "wed", label: "Wed" },
  { key: "thu", label: "" },
  { key: "fri", label: "Fri" },
  { key: "sat", label: "" },
  { key: "sun", label: "Sun" },
];

const SUN_FIRST_DAYS = [
  { key: "sun", label: "Sun" },
  { key: "mon", label: "" },
  { key: "tue", label: "Tue" },
  { key: "wed", label: "" },
  { key: "thu", label: "Thu" },
  { key: "fri", label: "" },
  { key: "sat", label: "Sat" },
];

const LEGEND_LEVELS = [1, 2, 3, 4, 5];

function useContainerWidth() {
  const [node, setNode] = useState<HTMLDivElement | null>(null);
  const [width, setWidth] = useState(0);

  useEffect(() => {
    if (!node) return;
    const update = () => setWidth(node.getBoundingClientRect().width);
    update();
    const observer = new ResizeObserver(update);
    observer.observe(node);
    return () => observer.disconnect();
  }, [node]);

  return [setNode, width] as const;
}

export default function ActivityGrid({ month, year, artistId, albumId, trackId }: Props) {
  const args: ListenActivityQuery = {
    step: "day",
    range: ACTIVITY_WEEKS * 7,
    ...(month ? { month } : {}),
    ...(year ? { year } : {}),
    ...(artistId ? { artist_id: artistId } : {}),
    ...(albumId ? { album_id: albumId } : {}),
    ...(trackId ? { track_id: trackId } : {}),
  };
  const { isPending, isError, data, error } = useQuery(listenActivityQueryOptions(args));

  const [containerRef, containerWidth] = useContainerWidth();
  const [activeIdx, setActiveIdx] = useState<number | null>(null);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [tooltipPos, setTooltipPos] = useState({
    x: 0,
    y: 0,
    below: false,
  });
  const gridWrapRef = useRef<HTMLDivElement>(null);
  const summaryId = useId();
  const tooltipId = useId();
  const [now] = useState(() => new Date());

  const firstDay = getActivityFirstDay(navigator.language);
  const allCells = useMemo(
    () => buildActivityCells(data?.activity ?? [], now, firstDay),
    [data?.activity, now, firstDay],
  );
  const cells = useMemo(() => getVisibleActivityCells(allCells, containerWidth), [allCells, containerWidth]);

  const maxListens = cells.reduce((max, c) => Math.max(max, c.listens), 0);
  const safeShownIdx =
    (hoverIdx ?? activeIdx) !== null && (hoverIdx ?? activeIdx)! < cells.length ? (hoverIdx ?? activeIdx) : null;
  const shownCell = safeShownIdx !== null ? cells[safeShownIdx] : undefined;

  useLayoutEffect(() => {
    if (safeShownIdx === null || safeShownIdx >= cells.length) return;
    const wrap = gridWrapRef.current;
    const cellEl = wrap?.querySelector<HTMLElement>(`[data-activity-index="${safeShownIdx}"]`);
    if (!wrap || !cellEl) return;
    const rawX = cellEl.offsetLeft + cellEl.offsetWidth / 2;
    const half = 72;
    const wrapWidth = wrap.clientWidth;
    const x = wrapWidth > half * 2 ? Math.min(Math.max(rawX, half), wrapWidth - half) : wrapWidth / 2;
    const below = cellEl.offsetTop < 40;
    setTooltipPos({
      x,
      y: below ? cellEl.offsetTop + cellEl.offsetHeight : cellEl.offsetTop,
      below,
    });
  }, [safeShownIdx, cells]);

  if (isPending) {
    return <ActivityGridSkeleton />;
  } else if (isError) {
    return (
      <div className="w-full max-w-[550px]">
        <CardHeader>{header}</CardHeader>
        <p className="text-error">Error: {error.message}</p>
      </div>
    );
  }

  const CELL_GAP = "gap-[2px] md:gap-[3px]";
  const CELL_RADIUS = "rounded-[2px]";
  const weeksCount = cells.length / 7;
  const dayLabels = firstDay == 1 ? MON_FIRST_DAYS : SUN_FIRST_DAYS;

  const summary = getActivitySummary(cells);
  const monthLabels = getMonthLabels(cells, containerWidth);

  const defaultActiveIdx = Math.max(0, cells.length - 11);

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape") {
      setActiveIdx(null);
      setHoverIdx(null);
      return;
    }
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight" && e.key !== "ArrowUp" && e.key !== "ArrowDown") {
      return;
    }
    e.preventDefault();
    const current = activeIdx !== null && activeIdx < cells.length ? activeIdx : defaultActiveIdx;
    let next = current;
    if (e.key === "ArrowLeft") next = current - 7;
    else if (e.key === "ArrowRight") next = current + 7;
    else if (e.key === "ArrowUp") next = current - 1;
    else next = current + 1;
    if (e.key === "ArrowUp" && current % 7 === 0) next = current;
    if (e.key === "ArrowDown" && current % 7 === 6) next = current;
    next = Math.max(0, Math.min(cells.length - 1, next));
    setHoverIdx(null);
    setActiveIdx(next);
  };

  const legendSteps = LEGEND_LEVELS.map((level) => ({
    level,
    opacity: getBlendAmount((maxListens * level) / 5, maxListens),
  }));

  return (
    <div ref={containerRef} className="flex flex-col items-start w-full max-w-[550px]">
      <CardHeader isOffset>{header}</CardHeader>
      <div className="flex flex-col w-full min-w-0 items-center gap-6 pt-4 sm:pt-6 px-4 sm:px-7 pb-4 sm:pb-5">
        <div ref={gridWrapRef} className="relative flex flex-col gap-1 w-full">
          <div
            aria-hidden="true"
            className={`grid w-full ${CELL_GAP}`}
            style={{
              gridTemplateColumns: `auto repeat(${weeksCount}, minmax(0, 1fr))`,
            }}
          >
            <div style={{ gridColumn: 1, gridRow: 1 }} className="w-5 sm:w-6 h-[10px]" />
            {monthLabels.map(({ col, label }) => (
              <div
                key={`${col}-${label}`}
                style={{ gridColumn: col + 2, gridRow: 1 }}
                className="whitespace-nowrap text-[10px] leading-none text-fg-secondary"
              >
                {label}
              </div>
            ))}
          </div>
          <p id={summaryId} className="sr-only">
            {summary}
          </p>
          <div
            role="group"
            aria-label={`Listening activity over the last ${weeksCount} weeks`}
            aria-describedby={shownCell ? `${summaryId} ${tooltipId}` : summaryId}
            tabIndex={0}
            onKeyDown={handleKeyDown}
            onFocus={() => {
              if (activeIdx === null || activeIdx >= cells.length) {
                setActiveIdx(defaultActiveIdx);
              }
            }}
            onBlur={() => {
              setActiveIdx(null);
              setHoverIdx(null);
            }}
            onMouseLeave={() => setHoverIdx(null)}
            className={`grid w-full ${CELL_GAP} focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-fg-tertiary`}
            style={{
              gridTemplateColumns: `auto repeat(${weeksCount}, minmax(0, 1fr))`,
            }}
          >
            {dayLabels.map((day, index) => (
              <div
                key={day.key}
                aria-hidden="true"
                style={{ gridColumn: 1, gridRow: index + 1 }}
                className="relative w-5 sm:w-6"
              >
                <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[10px] sm:text-[11px] leading-none text-fg-secondary">
                  {day.label}
                </span>
              </div>
            ))}
            {cells.map((cell, idx) => (
              <div
                key={cell.date.toISOString()}
                data-activity-index={idx}
                aria-hidden="true"
                style={{
                  gridColumn: Math.floor(idx / 7) + 2,
                  gridRow: (idx % 7) + 1,
                }}
                className="w-full aspect-square"
                onMouseEnter={() => setHoverIdx(idx)}
                onClick={() => {
                  setHoverIdx(null);
                  setActiveIdx(idx);
                }}
              >
                {cell.isFuture ? (
                  <div className={`w-full h-full ${CELL_RADIUS}`} />
                ) : (
                  <div
                    style={{
                      display: "block",
                      background: cell.listens > 0 ? "var(--color-primary)" : "var(--color-bg-secondary)",
                      opacity: cell.listens > 0 ? getBlendAmount(cell.listens, maxListens) : 1,
                    }}
                    className={`w-full aspect-square ${CELL_RADIUS}`}
                  />
                )}
              </div>
            ))}
          </div>
          {shownCell && (
            <div
              id={tooltipId}
              role="tooltip"
              className="absolute z-50 pointer-events-none whitespace-nowrap rounded-lg border border-border bg-bg px-3 py-2 text-center text-[13px] text-fg"
              style={{
                left: tooltipPos.x,
                top: tooltipPos.y,
                transform: tooltipPos.below ? "translate(-50%, 8px)" : "translate(-50%, calc(-100% - 8px))",
              }}
            >
              {shownCell.date.toLocaleDateString()} · {formatPlays(shownCell.listens)}
            </div>
          )}
        </div>
        <div className="flex justify-around w-full">
          <div className="text-[11px] text-fg-secondary">
            Streak · <span className="text-primary">{data.streak}</span>
          </div>
          <div className="flex items-center gap-2 text-[11px] text-fg-secondary">
            <div>Less</div>
            <div className="grid grid-cols-5 gap-1">
              {legendSteps.map(({ level, opacity }) => (
                <div
                  style={{
                    display: "inline-block",
                    background: "var(--color-primary)",
                    opacity,
                  }}
                  key={`activity-legend-${level}`}
                  className="w-[8px] sm:w-[9px] h-[8px] sm:h-[9px] rounded-[2px]"
                />
              ))}
            </div>
            <div>More</div>
          </div>
        </div>
      </div>
    </div>
  );
}

function ActivityGridSkeleton() {
  const CELL_GAP = "gap-[2px] md:gap-[3px]";
  const CELL_RADIUS = "rounded-[2px]";

  const [containerRef, containerWidth] = useContainerWidth();
  const weeks = ACTIVITY_WEEKS - (containerWidth > 0 && containerWidth < ACTIVITY_COMPACT_WIDTH ? 10 : 0);
  const cellKeys = Array.from({ length: weeks * 7 }, (_, index) => `activity-skeleton-cell-${index + 1}`);

  return (
    <div ref={containerRef} className="flex flex-col items-start w-full max-w-[550px]">
      <CardHeader isOffset>{header}</CardHeader>
      <div className="flex flex-col w-full min-w-0 items-center gap-6 pt-4 sm:pt-6 px-4 sm:px-7 pb-4 sm:pb-5">
        <div className="flex flex-col gap-1 w-full">
          <div
            className={`grid w-full ${CELL_GAP}`}
            style={{
              gridTemplateColumns: `auto repeat(${weeks}, minmax(0, 1fr))`,
            }}
          >
            <div style={{ gridColumn: 1, gridRow: 1 }} className="w-5 sm:w-6 h-[10px]" />
            <div style={{ gridColumn: "2 / -1", gridRow: 1 }} className="h-[10px]" />
          </div>
          <div
            className={`grid w-full ${CELL_GAP}`}
            style={{
              gridTemplateColumns: `auto repeat(${weeks}, minmax(0, 1fr))`,
            }}
          >
            {MON_FIRST_DAYS.map((day, index) => (
              <div key={day.key} style={{ gridColumn: 1, gridRow: index + 1 }} className="relative w-5 sm:w-6">
                <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[10px] sm:text-[11px] leading-none text-fg-secondary">
                  {day.label}
                </span>
              </div>
            ))}
            {cellKeys.map((cellKey, index) => (
              <div
                key={cellKey}
                style={{
                  gridColumn: Math.floor(index / 7) + 2,
                  gridRow: (index % 7) + 1,
                }}
                className={`w-full aspect-square ${CELL_RADIUS} bg-bg animate-pulse`}
              />
            ))}
          </div>
        </div>
        <div className="flex justify-around w-full">
          <div className="w-16 h-3 bg-bg animate-pulse rounded-base" />
          <div className="flex items-center gap-2">
            <div className="w-8 h-3 bg-bg animate-pulse rounded-base" />
            <div className="grid grid-cols-5 gap-1">
              {LEGEND_LEVELS.map((level) => (
                <div
                  key={`activity-legend-${level}`}
                  className={`w-[8px] sm:w-[9px] h-[8px] sm:h-[9px] ${CELL_RADIUS} bg-bg animate-pulse`}
                />
              ))}
            </div>
            <div className="w-8 h-3 bg-bg animate-pulse rounded-base" />
          </div>
        </div>
      </div>
    </div>
  );
}
