import { type ImageList, type PaginatedResponse } from "api/api";
import { useEffect, useRef, useState } from "react";
import { useFetcher, useLocation, useNavigate } from "react-router";

import PeriodControls from "~/components/PeriodControls";
import { averageColor, toRgba } from "~/utils/color";

import { normalizePage } from "./chartLoader";

function isImageList(value: unknown): value is ImageList {
  return typeof value === "object" && value !== null && "small" in value && typeof value.small === "string";
}

function getFirstItemImage<T>(data: PaginatedResponse<T>): ImageList | undefined {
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

interface ChartLayoutProps<T> {
  title: "Top Albums" | "Top Tracks" | "Top Artists" | "Last Played";
  initialData: PaginatedResponse<T>;
  endpoint: string;
  render: (opts: {
    data: PaginatedResponse<T>;
    page: number;
    onNext: () => void;
    onPrev: () => void;
  }) => React.ReactNode;
}

export default function ChartLayout<T>({ title, initialData, endpoint, render }: ChartLayoutProps<T>) {
  const pgTitle = `${title} - Koito`;

  const fetcher = useFetcher<{ data: PaginatedResponse<T> }>();
  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);
  const currentPage = normalizePage(currentParams.get("page"));

  const data: PaginatedResponse<T> = fetcher.data?.data ?? initialData;

  const [bgColor, setBgColor] = useState<string>("(--color-bg)");

  useEffect(() => {
    if ((data?.items?.length ?? 0) === 0) return;

    const img = getFirstItemImage(data);
    if (!img) return;

    averageColor(img.small)
      .then((color) => {
        setBgColor(toRgba(color));
      })
      .catch(() => {});
  }, [data]);

  const previousSearch = useRef(location.search);
  useEffect(() => {
    if (previousSearch.current === location.search) return;
    previousSearch.current = location.search;
    fetcher.load(`/${endpoint}${location.search}`);
  }, [endpoint, fetcher, location.search]);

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
          {render({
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
