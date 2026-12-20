import { useQuery } from "@tanstack/react-query";

import { apiClient, unwrap, type Period } from "~/shared/api/client";

import PeriodSelector from "./PeriodSelector";
import CardHeader from "./primitives/CardHeader";
import TopItemList, { TopItemListSkeleton } from "./TopItemList";

interface Props {
  limit: number;
  period: string;
  className?: string;
  showSeeMore?: boolean;
  artistId?: number;
  albumId?: number;
  onPeriodChange?: (period: string) => void;
}

async function getTopTracks(args: {
  limit: number;
  period: Period;
  artist_id?: number;
  album_id?: number;
  page: number;
}) {
  return unwrap(await apiClient.GET("/apis/web/v1/top/tracks", { params: { query: args } }));
}

const TopTracks = (props: Props) => {
  const args = {
    limit: props.limit,
    period: props.period as Period,
    artist_id: props.artistId as number | undefined,
    album_id: props.albumId as number | undefined,
    page: 0,
  };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["top/tracks", args],
    queryFn: () => getTopTracks(args),
  });

  const header = "Top tracks";
  const periodPicker = props.onPeriodChange ? (
    <PeriodSelector compact current={props.period} setter={props.onPeriodChange} disableCache />
  ) : undefined;

  if (isPending) {
    return (
      <div className={props.className}>
        <CardHeader isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <div className="mt-7">
          <TopItemListSkeleton count={props.limit} ranked type="track" />
        </div>
      </div>
    );
  } else if (isError) {
    return (
      <div className={props.className}>
        <CardHeader isOffset right={periodPicker}>
          {header}
        </CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }
  if (!data.items) return null;

  let params = "";
  params += props.artistId ? `&artist_id=${props.artistId}` : "";
  params += props.albumId ? `&album_id=${props.albumId}` : "";

  const slug = `/chart/top/tracks?period=${props.period}&limit=100${params}`;

  if (!data.items[0]) {
    return (
      <div className={props.className}>
        <CardHeader isOffset right={periodPicker} to={`/chart/top/tracks?period=${props.period}${params}`}>
          {header}
        </CardHeader>
        <p className="ml-6 mt-6">Nothing to show</p>
      </div>
    );
  }

  return (
    <div className={props.className}>
      <CardHeader isOffset right={periodPicker} to={`/chart/top/tracks?period=${props.period}${params}`}>
        {header}
      </CardHeader>
      <div className="mt-7">
        <TopItemList ranked type="track" data={data} separators slug={slug} showSeeMore={props.showSeeMore} />
      </div>
    </div>
  );
};

export default TopTracks;
