import type { ReactNode } from "react";

import { useQuery } from "@tanstack/react-query";
import { useLocation, useNavigate } from "react-router";

import PeriodControls from "~/components/PeriodControls";
import useAverageGradient from "~/shared/hooks/useAverageGradient";

import { chartPageQueryOptions } from "../api/queries";
import { normalizePage, parseChartQuery, type ChartQuery } from "../model/query";
import { getFirstItemImage, type PaginatedData } from "../model/selectors";

interface ChartLayoutProps<T> {
  title: "Top Albums" | "Top Tracks" | "Top Artists" | "Last Played";
  endpoint: string;
  fetchPage: (query: ChartQuery) => Promise<PaginatedData<T>>;
  render: (opts: { data: PaginatedData<T>; page: number; onNext: () => void; onPrev: () => void }) => ReactNode;
}

export function ChartLayout<T>({ title, endpoint, fetchPage, render }: ChartLayoutProps<T>) {
  const pgTitle = `${title} - Koito`;

  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);
  const currentPage = normalizePage(currentParams.get("page"));
  const query = parseChartQuery(currentParams);

  const { data, isPending, isError, error } = useQuery(chartPageQueryOptions(endpoint, query, fetchPage));

  const firstImage = data && (data.items?.length ?? 0) > 0 ? getFirstItemImage(data) : undefined;
  const bgColor = useAverageGradient(firstImage?.small);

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
      <div className="w-[calc(100%-0.75rem)] sm:w-17/20 mx-auto ml-3 sm:ml-18 mt-6 sm:mt-12">
        <h1>{title}</h1>
        <PeriodControls defaultPeriod="day" />
        <div className="mt-10 sm:mt-20 flex mx-auto justify-between">
          {isPending && <p>Loading...</p>}
          {isError && <p className="text-error">Error: {error.message}</p>}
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
