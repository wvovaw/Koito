import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";

import { apiClient, unwrap, type Listen, type Period } from "~/shared/api/client";
import { deleteListen } from "~/shared/api/operations";

import ListensTable from "./ListensTable";
import TrackMergeModal from "./modals/TrackMergeModal";
import CardHeader from "./primitives/CardHeader";

interface Props {
  limit: number;
  artistId?: number;
  albumId?: number;
  trackId?: number;
  hideArtists?: boolean;
  showNowPlaying?: boolean;
  showSeeMore?: boolean;
}

async function getLastListens(args: {
  limit: number;
  period: Period;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
  page: number;
}) {
  return unwrap(await apiClient.GET("/apis/web/v1/listens", { params: { query: args } }));
}

async function getNowPlaying() {
  return unwrap(await apiClient.GET("/apis/web/v1/now-playing"));
}

const sizeClasses = "w-full";

const columnsClasses = "grid grid-cols-1 @min-[1000px]:grid-cols-2 @min-[1000px]:gap-x-10";

export default function LastPlays(props: Props) {
  const args = {
    limit: props.limit,
    period: "all_time" as const,
    artist_id: props.artistId as number | undefined,
    album_id: props.albumId as number | undefined,
    track_id: props.trackId,
    page: 0,
  };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["last-listens", args],
    queryFn: () => getLastListens(args),
  });
  const { data: npData } = useQuery({
    queryKey: ["now-playing"],
    queryFn: () => getNowPlaying(),
  });

  const header = "Last played";
  const queryClient = useQueryClient();

  const [deletedIds, setDeletedIds] = useState<Set<number>>(new Set());
  const [mergeTrack, setMergeTrack] = useState<Listen["track"] | null>(null);

  const deleteMutation = useMutation({
    mutationFn: (listen: Listen) => deleteListen(listen.id),
    onSuccess: (_data, listen) => {
      setDeletedIds((prev) => new Set(prev).add(listen.id));
      void queryClient.invalidateQueries({ queryKey: ["last-listens"] });
      void queryClient.invalidateQueries({ queryKey: ["listens"] });
    },
    onError: (err) => {
      console.error("Error deleting listen:", err);
    },
  });

  const handleDelete = (listen: Listen) => {
    deleteMutation.mutate(listen);
  };

  const playing = npData?.currently_playing ? npData : undefined;

  const showNP = (): boolean => {
    if (!props.showNowPlaying || !playing) return false;

    const { albumId, artistId, trackId } = props;
    const track = playing.track;

    if (!albumId && !artistId && !trackId) return true;

    if (albumId) return track.album_id === albumId;
    if (artistId) return track.artists.some((a) => a.id === artistId);
    if (trackId) return track.id === trackId;

    return false;
  };

  let params = "";
  params += props.artistId ? `&artist_id=${props.artistId}` : "";
  params += props.albumId ? `&album_id=${props.albumId}` : "";
  params += props.trackId ? `&track_id=${props.trackId}` : "";

  if (isPending) {
    return <LastPlaysSkeleton limit={props.limit} />;
  } else if (isError) {
    return (
      <div className={`${sizeClasses}`}>
        <h3>{header}</h3>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  const listens = data.items.filter((item) => !deletedIds.has(item.id));
  const isNowPlaying = showNP();
  const splitIndex = Math.min(
    listens.length,
    Math.max(0, Math.ceil((listens.length + (isNowPlaying ? 1 : 0)) / 2) - (isNowPlaying ? 1 : 0)),
  );
  const firstColumn = listens.slice(0, splitIndex);
  const secondColumn = listens.slice(splitIndex);

  return (
    <>
      <div className={`@container text-[13px] sm:text-[15px] ${sizeClasses}`}>
        <CardHeader to={`/listens?period=all_time${params}`}>{header}</CardHeader>
        {listens.length < 1 && !isNowPlaying ? (
          "Nothing to show"
        ) : (
          <div className={columnsClasses}>
            <div className="mt-6">
              <ListensTable
                listens={firstColumn}
                npData={playing}
                showNP={isNowPlaying}
                hideArtists={props.hideArtists}
                onDelete={handleDelete}
                onMerge={setMergeTrack}
                className=""
              />
            </div>
            {secondColumn.length > 0 && (
              <div className="border-t border-(--color-bg-tertiary) @min-[1000px]:mt-6 @min-[1000px]:border-t-0">
                <ListensTable
                  listens={secondColumn}
                  npData={playing}
                  showNP={false}
                  hideArtists={props.hideArtists}
                  onDelete={handleDelete}
                  onMerge={setMergeTrack}
                  className=""
                />
              </div>
            )}
          </div>
        )}
        {props.showSeeMore && data.has_next_page && (
          <div className="flex items-center w-full mt-2">
            <Link
              to={`/listens?period=all_time${params}`}
              className="inline-block w-fit mx-auto text-(--color-fg-secondary) hover:text-(--color-fg) hover:cursor-pointer"
            >
              SEE MORE →
            </Link>
          </div>
        )}
      </div>
      {mergeTrack && <TrackMergeModal track={mergeTrack} onClose={() => setMergeTrack(null)} />}
    </>
  );
}

interface LastPlaysSkeleton {
  limit: number;
}

export function LastPlaysSkeleton({ limit }: LastPlaysSkeleton) {
  const firstCount = Math.ceil(limit / 2);
  const counts = [firstCount, limit - firstCount];

  return (
    <div className={`@container text-[13px] sm:text-[15px] ${sizeClasses}`}>
      <CardHeader>Last played</CardHeader>
      <div className={columnsClasses}>
        {counts.map((count, columnIndex) => (
          <div key={columnIndex} className={`flex flex-col ${columnIndex === 0 ? "mt-6" : "@min-[1000px]:mt-6"}`}>
            {Array.from({ length: count }).map((_, i) => (
              <div key={i} className="flex items-center gap-3.5 py-3 last:border-none">
                {/* Thumbnail */}
                <div className="w-10 h-10 shrink-0 bg-secondary animate-pulse rounded-(--border-radius)" />
                {/* Track + artist */}
                <div className="flex flex-col gap-1.5 flex-1 min-w-0">
                  <div className="h-3.5 w-40 bg-secondary animate-pulse rounded-(--border-radius)" />
                </div>
                {/* Timestamp */}
                <div className="h-3 w-16 shrink-0 bg-secondary animate-pulse rounded-(--border-radius)" />
              </div>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
