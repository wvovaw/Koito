import TopItemList from "~/components/TopItemList";
import { apiClient, unwrap, type PaginatedArtistsResponse, type RankedArtist } from "~/shared/api/client";

import ChartLayout from "./ChartLayout";
import { type ChartQuery } from "./chartLoader";

async function fetchArtists(query: ChartQuery): Promise<PaginatedArtistsResponse> {
  return unwrap(await apiClient.GET("/apis/web/v1/top/artists", { params: { query } }));
}

export default function ArtistChart() {
  return (
    <ChartLayout<RankedArtist>
      title="Top Artists"
      endpoint="chart/top/artists"
      fetchPage={fetchArtists}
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
