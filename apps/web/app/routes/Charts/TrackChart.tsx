import TopItemList from "~/components/TopItemList";
import { apiClient, unwrap, type PaginatedTracksResponse, type RankedTrack } from "~/shared/api/client";
import { Pagination } from "~/shared/ui/Pagination";

import ChartLayout from "./ChartLayout";
import { type ChartQuery } from "./chartLoader";

async function fetchTracks(query: ChartQuery): Promise<PaginatedTracksResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/top/tracks", { params: { query } }));
}

export default function TrackChart() {
  return (
    <ChartLayout<RankedTrack>
      title="Top Tracks"
      endpoint="chart/top/tracks"
      fetchPage={fetchTracks}
      render={({ data, page, onNext, onPrev }) => (
        <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
          <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
          <TopItemList ranked separators data={data} className="w-full" type="track" slug="" />
          <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
        </div>
      )}
    />
  );
}
