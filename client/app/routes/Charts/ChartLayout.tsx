import { useFetcher, useLocation, useNavigate } from "react-router";
import { useEffect, useState } from "react";
import { average } from "color.js";
import { type PaginatedResponse } from "api/api";
import PeriodControls from "~/components/PeriodControls";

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

export default function ChartLayout<T>({
  title,
  initialData,
  endpoint,
  render,
}: ChartLayoutProps<T>) {
  const pgTitle = `${title} - Koito`;

  const fetcher = useFetcher();
  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);
  const currentPage = parseInt(currentParams.get("page") || "1", 10);

  const data: PaginatedResponse<T> = fetcher.data?.[endpoint]
    ? fetcher.data[endpoint]
    : initialData;

  const [bgColor, setBgColor] = useState<string>("(--color-bg)");

  useEffect(() => {
    if ((data?.items?.length ?? 0) === 0) return;

    const img = (data.items[0] as any)?.item?.image;
    if (!img) return;

    average(img.small, { amount: 1 }).then((color) => {
      setBgColor(`rgba(${color[0]},${color[1]},${color[2]},0.2)`);
    });
  }, [data]);

  useEffect(() => {
    fetcher.load(`/${endpoint}?${currentParams.toString()}`);
  }, [location.search]);

  const setPage = (nextPage: number) => {
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("page", String(nextPage));
    const url = `/${endpoint}?${nextParams.toString()}`;
    fetcher.load(url);
    navigate(url, { replace: false });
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
