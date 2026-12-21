import type { ReactNode } from "react";

import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import type { ImageList } from "~/shared/api/client";

import { averageColor, toRgba } from "~/utils/color";

import PeriodControls from "../../components/PeriodControls";
import { normalizePage, parseChartQuery, type ChartQuery } from "./chartLoader";

function isImageList(value: unknown): value is ImageList {
  return typeof value === "object" && value !== null && "small" in value && typeof value.small === "string";
}

function getFirstItemImage<T>(data: PaginatedData<T>): ImageList | undefined {
  const first: unknown = data.items[0];
  if (!first || typeof first !== "object") return undefined;

  if ("item" in first) {
    const item = first.item;
    if (item && typeof item === "object" && "image" in item && isImageList(item.image)) {
      return item.image;
    }
  }
  if ("track" in first) {
    const track = first.track;
    if (track && typeof track === "object" && "image" in track && isImageList(track.image)) {
      return track.image;
    }
  }
  return undefined;
}

interface PaginatedData<T> {
  items: T[];
  total_record_count: number;
  has_next_page: boolean;
  current_page: number;
  items_per_page: number;
}

interface ChartLayoutProps<T> {
  title: "Top Albums" | "Top Tracks" | "Top Artists" | "Last Played";
  endpoint: string;
  fetchPage: (query: ChartQuery) => Promise<PaginatedData<T>>;
  render: (opts: { data: PaginatedData<T>; page: number; onNext: () => void; onPrev: () => void }) => ReactNode;
}

export default function ChartLayout<T>({ title, endpoint, fetchPage, render }: ChartLayoutProps<T>) {
  const pgTitle = `${title} - Koito`;

  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);
  const currentPage = normalizePage(currentParams.get("page"));
  const query = parseChartQuery(currentParams);

  const { data, isPending, isError, error } = useQuery({
    queryKey: [endpoint, query],
    queryFn: () => fetchPage(query),
  });

  const [bgColor, setBgColor] = useState<string>("(--color-bg)");

  useEffect(() => {
    if (!data || (data.items?.length ?? 0) === 0) return;

    const img = getFirstItemImage(data);
    if (!img) return;

    averageColor(img.small)
      .then((color) => {
        setBgColor(toRgba(color));
      })
      .catch(() => {});
  }, [data]);

  const setPage = (nextPage: number) => {
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("page", String(nextPage));
    navigate(`/${endpoint}?${nextParams.toString()}`);
  };

  const handleNextPage = () => setPage(currentPage + 1);
  const handlePrevPage = () => setPage(currentPage - 1);

  return (
    <div
      className="w-full min-h-screen"
      style={{
        background: `linear-gradient(to bottom, ${bgColor}, transparent 600px)`,
      }}
    >
      <title>{pgTitle}</title>
      <meta property="og:title" content={pgTitle} />
      <meta name="description" content={pgTitle} />
      <div className="w-(100%-3) sm:w-17/20 mx-auto ml-3 sm:ml-18 mt-6 sm:mt-12">
        <h1>{title}</h1>
        <PeriodControls defaultPeriod="day" />
        <div className="mt-10 sm:mt-20 flex mx-auto justify-between">
          {isPending && <p>Loading...</p>}
          {isError && <p className="error">Error: {error.message}</p>}
          {data &&
            render({
              data,
              page: currentPage,
              onNext: handleNextPage,
              onPrev: handlePrevPage,
            })}
        </div>
      </div>
    </div>
  );
}
