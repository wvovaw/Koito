import { useQuery } from "@tanstack/react-query";

import { isPeriod, type Period } from "~/shared/api/client";

import { topTracksQueryOptions } from "../api/queries";
import { topConfig } from "../model/top";
import { TopHeader } from "./TopHeader";
import TopItemList, { TopItemListSkeleton } from "./TopItemList";

interface Props {
  limit: number;
  period: string;
  className?: string;
  showSeeMore?: boolean;
  artistId?: number;
  albumId?: number;
  onPeriodChange?: (period: Period) => void;
}

export function TopTracks(props: Props) {
  const args = {
    limit: props.limit,
    period: isPeriod(props.period) ? props.period : undefined,
    artist_id: props.artistId,
    album_id: props.albumId,
    page: 0,
  };
  const { isPending, isError, data, error } = useQuery(topTracksQueryOptions(args));

  const header = topConfig.track.title;

  if (isPending) {
    return (
      <div className={props.className}>
        <TopHeader title={header} period={props.period} onPeriodChange={props.onPeriodChange} />
        <div className="mt-7">
          <TopItemListSkeleton count={props.limit} ranked type="track" />
        </div>
      </div>
    );
  }

  if (isError) {
    return (
      <div className={props.className}>
        <TopHeader title={header} period={props.period} onPeriodChange={props.onPeriodChange} />
        <p className="text-error">Error: {error.message}</p>
      </div>
    );
  }

  let params = "";
  params += props.artistId ? `&artist_id=${props.artistId}` : "";
  params += props.albumId ? `&album_id=${props.albumId}` : "";

  const chartLink = `${topConfig.track.chartPath}?period=${props.period}${params}`;
  const slug = `${topConfig.track.chartPath}?period=${props.period}&limit=100${params}`;

  if (!data.items[0]) {
    return (
      <div className={props.className}>
        <TopHeader title={header} period={props.period} onPeriodChange={props.onPeriodChange} to={chartLink} />
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  return (
    <div className={props.className}>
      <TopHeader title={header} period={props.period} onPeriodChange={props.onPeriodChange} to={chartLink} />
      <div className="mt-7">
        <TopItemList ranked type="track" data={data} separators slug={slug} showSeeMore={props.showSeeMore} />
      </div>
    </div>
  );
}
