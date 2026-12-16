import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { useQuery } from "@tanstack/react-query";
import {
  apiFetch,
  type ListenActivityResponse,
} from "api/api";
import { formatPlays } from "~/utils/utils";
import CardHeader from "./primitives/CardHeader";

interface Props {
  step?: string;
  range?: number;
  month?: number;
  year?: number;
  artistId?: number;
  albumId?: number;
  trackId?: number;
  configurable?: boolean;
  autoAdjust?: boolean;
}

interface ActivityCell {
  date: Date;
  listens: number;
  isFuture: boolean;
}

const getActivity = (args: {
  step: string;
  range: number;
  month: number;
  year: number;
  artist_id: number;
  album_id: number;
  track_id: number;
}) => apiFetch<ListenActivityResponse>("/apis/web/v1/listen-activity", args);

const header = "Activity";

const NUM_WEEKS = 36;
const COMPACT_CONTAINER_WIDTH = 480;

const getBlendAmount = (v: number, t: number): number => {
  if (t <= 0) return 0.1;
  v = Math.min(v, t);
  return 0.1 + (v / t) * 0.9;
};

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

export default function ActivityGrid({
  month = 0,
  year = 0,
  artistId = 0,
  albumId = 0,
  trackId = 0,
}: Props) {
  const args = {
    step: "day",
    range: NUM_WEEKS * 7,
    month,
    year,
    artist_id: artistId,
    album_id: albumId,
    track_id: trackId,
  };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["listen-activity", args],
    queryFn: () => getActivity(args),
  });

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

  // Build a lookup from normalized date key → listen count
  const listenMap = new Map<string, number>();
  for (const item of data?.activity ?? []) {
    const d = new Date(item.start_time);
    const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
    listenMap.set(key, item.listens);
  }

  let firstDay = 1;
  try {
    // This doesn't work in Firefox
    // https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Intl/Locale/getWeekInfo
    firstDay = new Intl.Locale(navigator.language).getWeekInfo().firstDay;
  } catch (err) {
    console.log(err);
  }

  // Align the grid to calendar weeks (Monday = row 0, Sunday = row 6).
  // Column 0 is the oldest week; the last column is the current (partial) week.
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const daysSinceMonday = (today.getDay() + (7 - firstDay)) % 7; // Mon=0 … Sun=6
  const gridStart = new Date(today);
  gridStart.setDate(
    gridStart.getDate() - daysSinceMonday - (NUM_WEEKS - 1) * 7,
  );

  const allCells: ActivityCell[] = [];
  for (let col = 0; col < NUM_WEEKS; col++) {
    for (let row = 0; row < 7; row++) {
      const date = new Date(gridStart);
      date.setDate(date.getDate() + col * 7 + row);
      const isFuture = date > today;
      const key = `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
      allCells.push({ date, listens: listenMap.get(key) ?? 0, isFuture });
    }
  }

  const isCompact =
    containerWidth > 0 && containerWidth < COMPACT_CONTAINER_WIDTH;
  // remove 10 oldest weeks so cells stay readable in narrow containers
  const cells = isCompact ? allCells.slice(10 * 7) : allCells;

  const maxListens = cells.reduce((max, c) => Math.max(max, c.listens), 0);
  const safeShownIdx =
    (hoverIdx ?? activeIdx) !== null && (hoverIdx ?? activeIdx)! < cells.length
      ? (hoverIdx ?? activeIdx)
      : null;
  const shownCell = safeShownIdx !== null ? cells[safeShownIdx] : undefined;

  useLayoutEffect(() => {
    if (safeShownIdx === null) return;
    const wrap = gridWrapRef.current;
    const cellEl = wrap?.querySelector<HTMLElement>(
      `[data-activity-index="${safeShownIdx}"]`,
    );
    if (!wrap || !cellEl) return;
    const rawX = cellEl.offsetLeft + cellEl.offsetWidth / 2;
    const half = 72;
    const wrapWidth = wrap.clientWidth;
    const x =
      wrapWidth > half * 2
        ? Math.min(Math.max(rawX, half), wrapWidth - half)
        : wrapWidth / 2;
    const below = cellEl.offsetTop < 40;
    setTooltipPos({
      x,
      y: below ? cellEl.offsetTop + cellEl.offsetHeight : cellEl.offsetTop,
      below,
    });
  }, [safeShownIdx, cells.length, containerWidth]);

  if (isPending) {
    return <ActivityGridSkeleton />;
  } else if (isError) {
    return (
      <div className="w-full max-w-[550px]">
        <CardHeader>{header}</CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  const CELL_GAP = "gap-[2px] md:gap-[3px]";
  const CELL_RADIUS = "rounded-[2px]";
  const weeksCount = cells.length / 7;
  const DAY_LABELS =
    firstDay == 1
      ? ["Mon", "", "Wed", "", "Fri", "", "Sun"]
      : ["Sun", "", "Tue", "", "Thu", "", "Sat"];

  const daysWithListens = cells.filter((c) => c.listens > 0).length;
  const totalPlays = cells.reduce((sum, c) => sum + c.listens, 0);
  let busiest = cells[0];
  for (const c of cells) {
    if (c.listens > busiest.listens) busiest = c;
  }
  const summary =
    !busiest || busiest.listens === 0
      ? `No listens in the last ${weeksCount} weeks. Use arrow keys to explore days.`
      : `${daysWithListens} ${daysWithListens === 1 ? "day" : "days"} with listens, ${totalPlays} total plays. Busiest day: ${busiest.date.toLocaleDateString()} with ${formatPlays(busiest.listens)}. Use arrow keys to explore days.`;

  const gridWidth = Math.max(
    0,
    containerWidth - (containerWidth >= 640 ? 56 : 32),
  );
  const dayColWidth = containerWidth >= 640 ? 24 : 20;
  const colPitch =
    weeksCount > 0 ? (gridWidth - dayColWidth) / weeksCount : 0;
  let lastLabelCol = -1;
  let prevMonth = -1;
  const monthLabels: { col: number; label: string }[] = [];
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

  const defaultActiveIdx = Math.max(0, cells.length - 11);

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape") {
      setActiveIdx(null);
      setHoverIdx(null);
      return;
    }
    if (
      e.key !== "ArrowLeft" &&
      e.key !== "ArrowRight" &&
      e.key !== "ArrowUp" &&
      e.key !== "ArrowDown"
    ) {
      return;
    }
    e.preventDefault();
    const current =
      activeIdx !== null && activeIdx < cells.length
        ? activeIdx
        : defaultActiveIdx;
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

  const legendSteps = [1, 2, 3, 4, 5].map((i) =>
    getBlendAmount((maxListens * i) / 5, maxListens),
  );

  return (
    <div
      ref={containerRef}
      className="flex flex-col items-start w-full max-w-[550px]"
    >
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
            <div
              style={{ gridColumn: 1, gridRow: 1 }}
              className="w-5 sm:w-6 h-[10px]"
            />
            {monthLabels.map(({ col, label }) => (
              <div
                key={`${col}-${label}`}
                style={{ gridColumn: col + 2, gridRow: 1 }}
                className="whitespace-nowrap text-[10px] leading-none text-(--color-fg-secondary)"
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
            className={`grid w-full ${CELL_GAP} focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-(--color-fg-tertiary)`}
            style={{
              gridTemplateColumns: `auto repeat(${weeksCount}, minmax(0, 1fr))`,
            }}
          >
            {DAY_LABELS.map((label, i) => (
              <div
                key={i}
                aria-hidden="true"
                style={{ gridColumn: 1, gridRow: i + 1 }}
                className="relative w-5 sm:w-6"
              >
                <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[10px] sm:text-[11px] leading-none text-(--color-fg-secondary)">
                  {label}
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
                      background:
                        cell.listens > 0
                          ? "var(--color-primary)"
                          : "var(--color-bg-secondary)",
                      opacity:
                        cell.listens > 0
                          ? getBlendAmount(cell.listens, maxListens)
                          : 1,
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
              className="absolute z-50 pointer-events-none whitespace-nowrap rounded-lg border border-(--color-bg-tertiary) bg-(--color-bg) px-3 py-2 text-center text-[13px] color-fg"
              style={{
                left: tooltipPos.x,
                top: tooltipPos.y,
                transform: tooltipPos.below
                  ? "translate(-50%, 8px)"
                  : "translate(-50%, calc(-100% - 8px))",
              }}
            >
              {shownCell.date.toLocaleDateString()} ·{" "}
              {formatPlays(shownCell.listens)}
            </div>
          )}
        </div>
        <div className="flex justify-around w-full">
          <div className="text-[11px] color-fg-secondary">
            Streak ·{" "}
            <span className="text-(--color-primary)">{data.streak}</span>
          </div>
          <div className="flex items-center gap-2 text-[11px] color-fg-secondary">
            <div>Less</div>
            <div className="grid grid-cols-5 gap-1">
              {legendSteps.map((opacity, i) => (
                <div
                  style={{
                    display: "inline-block",
                    background: "var(--color-primary)",
                    opacity,
                  }}
                  key={`activity_grid_legend_${i + 1}`}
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
  const DAY_LABELS = ["Mon", "", "Wed", "", "Fri", "", "Sun"];

  const [containerRef, containerWidth] = useContainerWidth();
  const weeks =
    NUM_WEEKS -
    (containerWidth > 0 && containerWidth < COMPACT_CONTAINER_WIDTH ? 10 : 0);

  return (
    <div
      ref={containerRef}
      className="flex flex-col items-start w-full max-w-[550px]"
    >
      <CardHeader isOffset>{header}</CardHeader>
      <div className="flex flex-col w-full min-w-0 items-center gap-6 pt-4 sm:pt-6 px-4 sm:px-7 pb-4 sm:pb-5">
        <div className="flex flex-col gap-1 w-full">
          <div
            className={`grid w-full ${CELL_GAP}`}
            style={{
              gridTemplateColumns: `auto repeat(${weeks}, minmax(0, 1fr))`,
            }}
          >
            <div
              style={{ gridColumn: 1, gridRow: 1 }}
              className="w-5 sm:w-6 h-[10px]"
            />
            <div
              style={{ gridColumn: "2 / -1", gridRow: 1 }}
              className="h-[10px]"
            />
          </div>
          <div
            className={`grid w-full ${CELL_GAP}`}
            style={{
              gridTemplateColumns: `auto repeat(${weeks}, minmax(0, 1fr))`,
            }}
          >
            {DAY_LABELS.map((label, i) => (
              <div
                key={i}
                style={{ gridColumn: 1, gridRow: i + 1 }}
                className="relative w-5 sm:w-6"
              >
                <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[10px] sm:text-[11px] leading-none text-(--color-fg-secondary)">
                  {label}
                </span>
              </div>
            ))}
            {Array.from({ length: weeks * 7 }).map((_, i) => (
              <div
                key={i}
                style={{
                  gridColumn: Math.floor(i / 7) + 2,
                  gridRow: (i % 7) + 1,
                }}
                className={`w-full aspect-square ${CELL_RADIUS} bg animate-pulse`}
              />
            ))}
          </div>
        </div>
        <div className="flex justify-around w-full">
          <div className="w-16 h-3 bg animate-pulse rounded-(--border-radius)" />
          <div className="flex items-center gap-2">
            <div className="w-8 h-3 bg animate-pulse rounded-(--border-radius)" />
            <div className="grid grid-cols-5 gap-1">
              {Array.from({ length: 5 }).map((_, i) => (
                <div
                  key={i}
                  className={`w-[8px] sm:w-[9px] h-[8px] sm:h-[9px] ${CELL_RADIUS} bg animate-pulse`}
                />
              ))}
            </div>
            <div className="w-8 h-3 bg animate-pulse rounded-(--border-radius)" />
          </div>
        </div>
      </div>
    </div>
  );
}
