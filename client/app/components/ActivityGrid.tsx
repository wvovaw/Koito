import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Popup from "./Popup";
import {
  apiFetch,
  type ListenActivityItem,
  type ListenActivityResponse,
} from "api/api";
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

  let target = 100;
  if (trackId !== 0) {
    target = 5;
  } else if (albumId !== 0) {
    target = 10;
  } else if (artistId !== 0) {
    target = 20;
  }

  const getBlendAmount = (v: number, t: number): number => {
    v = Math.min(v, t);
    return 0.1 + (v / t) * 0.9;
  };

  // Build a lookup from normalized date key → listen count
  const listenMap = new Map<string, number>();
  for (const item of data.activity) {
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

  const cells: { date: Date; listens: number; isFuture: boolean }[] = [];
  for (let col = 0; col < NUM_WEEKS; col++) {
    for (let row = 0; row < 7; row++) {
      const date = new Date(gridStart);
      date.setDate(date.getDate() + col * 7 + row);
      const isFuture = date > today;
      const key = `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
      cells.push({ date, listens: listenMap.get(key) ?? 0, isFuture });
    }
  }

  if (containerWidth > 0 && containerWidth < COMPACT_CONTAINER_WIDTH) {
    // remove 10 oldest weeks so cells stay readable in narrow containers
    cells.splice(0, 10 * 7);
  }

  const CELL_GAP = "gap-[2px] md:gap-[3px]";
  const CELL_RADIUS = "rounded-[2px]";
  const weeksCount = cells.length / 7;
  const DAY_LABELS =
    firstDay == 1
      ? ["Mon", "", "Wed", "", "Fri", "", "Sun"]
      : ["Sun", "", "Tue", "", "Thu", "", "Sat"];

  return (
    <div
      ref={containerRef}
      className="flex flex-col items-start w-full max-w-[550px]"
    >
      <CardHeader isOffset>{header}</CardHeader>
      <div className="flex flex-col w-full min-w-0 items-center gap-6 pt-4 sm:pt-6 px-4 sm:px-7 pb-4 sm:pb-5">
        <div
          className={`grid w-full ${CELL_GAP}`}
          style={{
            gridTemplateColumns: `auto repeat(${weeksCount}, minmax(0, 1fr))`,
          }}
        >
          {DAY_LABELS.map((label, i) => (
            <div
              key={i}
              style={{ gridColumn: 1, gridRow: i + 1 }}
              className="relative w-5 sm:w-6"
            >
              <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[8px] sm:text-[10px] leading-none text-(--color-fg-secondary)">
                {label}
              </span>
            </div>
          ))}
          {cells.map((cell, idx) => (
            <div
              key={cell.date.toISOString()}
              style={{
                gridColumn: Math.floor(idx / 7) + 2,
                gridRow: (idx % 7) + 1,
              }}
              className="w-full aspect-square"
            >
              {cell.isFuture ? (
                <div className={`w-full h-full ${CELL_RADIUS}`} />
              ) : (
                <Popup
                  position="top"
                  space={12}
                  extraClasses="left-2"
                  inner={`${cell.date.toLocaleDateString()} ${
                    cell.listens
                  } plays`}
                >
                  <div
                    style={{
                      display: "block",
                      background:
                        cell.listens > 0
                          ? "var(--color-primary)"
                          : "var(--color-bg-secondary)",
                      opacity:
                        cell.listens > 0
                          ? getBlendAmount(cell.listens, target)
                          : 1,
                    }}
                    className={`w-full aspect-square ${CELL_RADIUS} ${
                      cell.listens > 0
                        ? ""
                        : "border-[1px] border-(--color-bg-tertiary)"
                    }`}
                  />
                </Popup>
              )}
            </div>
          ))}
        </div>
        <div className="flex justify-around w-full">
          <div className="text-[11px] color-fg-secondary">
            Streak ·{" "}
            <span className="text-(--color-primary)">{data.streak}</span>
          </div>
          <div className="flex items-center gap-2 text-[11px] color-fg-secondary">
            <div>Less</div>
            <div className="grid grid-cols-5 gap-1">
              {[1, 2, 3, 4, 5].map((i) => (
                <div
                  style={{
                    display: "inline-block",
                    background: "var(--color-primary)",
                    opacity: getBlendAmount(i, 5),
                  }}
                  key={`activity_grid_legend_${i}`}
                  className={`w-[8px] sm:w-[9px] h-[8px] sm:h-[9px] rounded-[3px] ${"border-[0.5px] border-(--color-bg-tertiary)"}`}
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
      <div className="flex flex-col w-full min-w-0 items-center gap-5 pt-4 sm:pt-6 px-4 sm:px-7 pb-4 sm:pb-5">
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
              <span className="absolute right-1 top-1/2 -translate-y-1/2 whitespace-nowrap text-[8px] sm:text-[10px] leading-none text-(--color-fg-secondary)">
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
        <div className="flex justify-around w-full">
          <div className="flex items-center gap-2">
            <div className="w-16 h-3 bg animate-pulse rounded-(--border-radius)" />
            <div className="grid grid-cols-5 gap-1">
              {Array.from({ length: 5 }).map((_, i) => (
                <div
                  key={i}
                  className={`w-[8px] sm:w-[9px] h-[8px] sm:h-[9px] ${CELL_RADIUS} bg animate-pulse`}
                />
              ))}
            </div>
            <div className="w-16 h-3 bg animate-pulse rounded-(--border-radius)" />
          </div>
        </div>
      </div>
    </div>
  );
}
