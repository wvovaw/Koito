import { useQuery } from "@tanstack/react-query";

import { apiClient, unwrap, type Period } from "~/shared/api/client";
import CardHeader from "~/shared/ui/CardHeader";
import { Skeleton } from "~/shared/ui/Skeleton";

async function getStats(period: Period) {
  return unwrap(await apiClient.GET("/apis/web/v1/stats", { params: { query: { period } } }));
}

export default function AllTimeStats() {
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["stats", "all_time"],
    queryFn: () => getStats("all_time"),
  });

  const header = "All time stats";

  if (isPending) {
    return <AllTimeStatsSkeleton />;
  } else if (isError) {
    return (
      <>
        <div>
          <h3>{header}</h3>
          <p className="text-error">Error: {error.message}</p>
        </div>
      </>
    );
  }

  const numberClasses = "header-font font-bold text-xl";

  return (
    <div>
      <CardHeader>{header}</CardHeader>
      <div className="flex gap-6">
        <div>
          <div className="mt-6">
            <span className={numberClasses} title={Math.floor(data.minutes_listened / 60) + " hours"}>
              {data.minutes_listened}
            </span>{" "}
            Minutes
          </div>
          <div>
            <span className={numberClasses}>{data.listen_count}</span> Plays
          </div>
          <div>
            <span className={numberClasses}>{data.track_count}</span> Tracks
          </div>
          <div>
            <span className={numberClasses}>{data.album_count}</span> Albums
          </div>
          <div>
            <span className={numberClasses}>{data.artist_count}</span> Artists
          </div>
        </div>
        <div>
          <div className="mt-6">
            <span className={numberClasses}>{data.days_active}</span> Days Active
          </div>
          <div>
            <span className={numberClasses}>{data.longest_streak}</span> Longest Streak
          </div>
          <div>
            <span className={numberClasses}>{data.avg_daily_plays.toFixed(1)}</span> Avg. Daily Plays
          </div>
          <div>
            <span className={numberClasses}>{data.tracks_per_artist.toFixed(1)}</span> Avg. Tracks / Artist
          </div>
          <div>
            <span className={numberClasses}>{data.albums_per_artist.toFixed(1)}</span> Avg. Albums / Artist
          </div>
        </div>
      </div>
    </div>
  );
}

export function AllTimeStatsSkeleton() {
  const bars = [
    { key: "minutes", width: 80 },
    { key: "plays", width: 60 },
    { key: "tracks", width: 70 },
    { key: "albums", width: 50 },
    { key: "artists", width: 60 },
  ];
  return (
    <div>
      <CardHeader>All time stats</CardHeader>
      <div className="flex gap-6">
        <div className="mt-6 flex flex-col gap-2">
          {bars.map((bar) => (
            <div key={bar.key} className="flex items-center gap-2">
              <Skeleton className="h-5" style={{ width: 40 }} />
              <Skeleton className="h-3" style={{ width: bar.width }} />
            </div>
          ))}
        </div>
        <div className="mt-6 flex flex-col gap-2">
          {bars.map((bar) => (
            <div key={bar.key} className="flex items-center gap-2">
              <Skeleton className="h-5" style={{ width: 40 }} />
              <Skeleton className="h-3" style={{ width: bar.width }} />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
