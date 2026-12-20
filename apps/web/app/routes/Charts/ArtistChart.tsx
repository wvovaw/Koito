import { type Artist, type PaginatedResponse, type Ranked } from "api/api";
import { useLoaderData, type LoaderFunctionArgs } from "react-router";

import TopItemList from "~/components/TopItemList";

import ChartLayout from "./ChartLayout";
import { loadChartPage, shouldRevalidateChartSearch } from "./chartLoader";

export async function clientLoader({ request }: LoaderFunctionArgs) {
  return loadChartPage<Ranked<Artist>>(request, "/apis/web/v1/top/artists", "Failed to load top artists");
}

export const shouldRevalidate = shouldRevalidateChartSearch;

export default function Artist() {
  const { data: initialData } = useLoaderData<{
    data: PaginatedResponse<Ranked<Artist>>;
  }>();

  return (
    <ChartLayout
      title="Top Artists"
      initialData={initialData}
      endpoint="chart/top/artists"
      render={({ data, page, onNext, onPrev }) => (
        <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
          <div className="flex gap-15 mx-auto">
            <button className="default" onClick={onPrev} disabled={page <= 1}>
              Prev
            </button>
            <button className="default" onClick={onNext} disabled={!data.has_next_page}>
              Next
            </button>
          </div>
          <TopItemList ranked separators data={data} className="w-full" type="artist" slug="" />
          <div className="flex gap-15 mx-auto">
            <button className="default" onClick={onPrev} disabled={page <= 1}>
              Prev
            </button>
            <button className="default" onClick={onNext} disabled={!data.has_next_page}>
              Next
            </button>
          </div>
        </div>
      )}
    />
  );
}
