import type {
  PaginatedAlbumsResponse,
  PaginatedArtistsResponse,
  PaginatedTracksResponse,
  RankedAlbum,
  RankedArtist,
  RankedTrack,
} from "~/shared/api/client";

import TopItemList from "~/components/TopItemList";
import { Pagination } from "~/shared/ui/Pagination";

import { fetchTopAlbums, fetchTopArtists, fetchTopTracks } from "../api/queries";
import { ChartLayout } from "./ChartLayout";

const chartConfigs = {
  albums: {
    title: "Top Albums",
    endpoint: "chart/top/albums",
    fetchPage: fetchTopAlbums,
    type: "album",
  },
  artists: {
    title: "Top Artists",
    endpoint: "chart/top/artists",
    fetchPage: fetchTopArtists,
    type: "artist",
  },
  tracks: {
    title: "Top Tracks",
    endpoint: "chart/top/tracks",
    fetchPage: fetchTopTracks,
    type: "track",
  },
} as const;

export type TopChartKind = keyof typeof chartConfigs;

type ChartItem = RankedAlbum | RankedArtist | RankedTrack;
type ChartListData = PaginatedAlbumsResponse | PaginatedArtistsResponse | PaginatedTracksResponse;

export function TopChart({ kind }: { kind: TopChartKind }) {
  const config = chartConfigs[kind];
  return (
    <ChartLayout<ChartItem>
      title={config.title}
      endpoint={config.endpoint}
      fetchPage={config.fetchPage}
      render={({ data, page, onNext, onPrev }) => (
        <div className="flex flex-col gap-5 text-sm md:text-[16px] w-11/12 max-w-[1000px]">
          <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
          <TopItemList ranked separators data={data as ChartListData} className="w-full" type={config.type} slug="" />
          <Pagination page={page} hasNextPage={data.has_next_page} onPrev={onPrev} onNext={onNext} />
        </div>
      )}
    />
  );
}
